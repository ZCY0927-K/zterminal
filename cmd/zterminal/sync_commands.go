package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"zecery.local/zterminal/internal/api"
	"zecery.local/zterminal/internal/config"
	"zecery.local/zterminal/internal/credentials"
)

type syncItem struct {
	directory bool
	version   string
	size      int64
}

func contentVersion(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func validRemoteName(name string) bool {
	if name == "" || name == "." || name == ".." ||
		strings.ContainsAny(name, "/\\") {
		return false
	}
	for _, r := range name {
		if r < 32 || r == 127 {
			return false
		}
	}
	return true
}

func checkWorkspace(root string) error {
	if !filepath.IsAbs(root) || root == filepath.Dir(root) {
		return errors.New("工作区不是安全的绝对路径")
	}
	info, err := os.Lstat(root)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("工作区不是普通目录")
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil || real != root {
		return errors.New("工作区路径不能包含符号链接")
	}
	return nil
}

// 检查根目录及所有已存在路径段，防止链接越界。
// 本地工作区不得由其他程序在检查与写入之间任意替换路径。
func localPath(root, relative string) (string, error) {
	if err := checkWorkspace(root); err != nil {
		return "", err
	}
	current := root
	for _, name := range strings.Split(relative, "/") {
		if !validRemoteName(name) {
			return "", errors.New("文件路径含不支持的目录段")
		}
		current = filepath.Join(current, name)
		info, err := os.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink != 0 ||
			(!info.IsDir() && !info.Mode().IsRegular()) {
			return "", errors.New("不允许符号链接或特殊文件")
		}
	}
	return current, nil
}

func scanLocal(root string) (map[string]syncItem, error) {
	if err := checkWorkspace(root); err != nil {
		return nil, err
	}
	result := make(map[string]syncItem)
	err := filepath.WalkDir(root, func(target string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if target == root {
			return nil
		}
		relative, err := filepath.Rel(root, target)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		if _, err := localPath(root, relative); err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		item := syncItem{directory: info.IsDir(), size: info.Size()}
		if !item.directory {
			if !info.Mode().IsRegular() {
				return errors.New("不允许同步特殊文件")
			}
			if stat, ok := info.Sys().(*syscall.Stat_t); ok && stat.Nlink != 1 {
				return errors.New("首版不支持多重硬链接文件")
			}
			const limit = 64 * 1024 * 1024
			if info.Size() > limit {
				return errors.New("本地文件超过首版工具的 64 MiB 限制")
			}
			file, err := os.Open(target)
			if err != nil {
				return err
			}
			data, readErr := io.ReadAll(io.LimitReader(file, limit+1))
			file.Close()
			if readErr != nil {
				return readErr
			}
			if len(data) > limit {
				return errors.New("本地文件读取期间超过大小限制")
			}
			item.version = contentVersion(data)
			item.size = int64(len(data))
		}
		result[relative] = item
		return nil
	})
	return result, err
}

func scanRemote(
	ctx context.Context, client *api.Client, token string,
) (map[string]syncItem, error) {
	result := make(map[string]syncItem)
	pending := []string{""}
	for len(pending) > 0 {
		directory := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		entries, err := client.Entries(ctx, token, directory)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if !validRemoteName(entry.Name) {
				return nil, errors.New("服务器返回不安全的文件名")
			}
			relative := path.Join(directory, entry.Name)
			if _, exists := result[relative]; exists {
				return nil, errors.New("服务器返回重复条目")
			}
			switch entry.Type {
			case "directory":
				result[relative] = syncItem{directory: true}
				pending = append(pending, relative)
			case "file":
				info, err := client.Entry(ctx, token, relative)
				if err != nil {
					return nil, err
				}
				if info.Type != "file" || len(info.Version) != 64 || info.Size < 0 {
					return nil, errors.New("服务器返回不合法文件信息")
				}
				if _, err := hex.DecodeString(info.Version); err != nil {
					return nil, errors.New("服务器文件版本格式不正确")
				}
				result[relative] = syncItem{
					version: info.Version, size: info.Size,
				}
			default:
				return nil, errors.New("服务器返回不支持的条目类型")
			}
		}
	}
	return result, nil
}

func saveDownloaded(root, relative string, old *syncItem, data []byte) error {
	target, err := localPath(root, relative)
	if err != nil {
		return err
	}

	// 下载结束后重新检查本地目标，不能静默覆盖下载期间的新修改。
	info, err := os.Lstat(target)
	if old == nil {
		if err == nil || !errors.Is(err, os.ErrNotExist) {
			return errors.New("本地目标已出现或无法检查，停止覆盖")
		}
	} else {
		if err != nil || !info.Mode().IsRegular() {
			return errors.New("本地文件已删除或类型变化")
		}
		current, err := os.ReadFile(target)
		if err != nil || contentVersion(current) != old.version {
			return errors.New("本地文件在同步期间变化，停止覆盖")
		}
	}

	temporary, err := os.CreateTemp(filepath.Dir(target), ".zterminal-download-*")
	if err != nil {
		return err
	}
	defer os.Remove(temporary.Name())
	defer temporary.Close()
	if err := temporary.Chmod(0600); err != nil {
		return err
	}
	if _, err := temporary.Write(data); err != nil {
		return err
	}
	if err := temporary.Sync(); err != nil {
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if _, err := localPath(root, relative); err != nil {
		return err
	}
	return os.Rename(temporary.Name(), target)
}

func runSync(direction string, args []string, out, errOut io.Writer) error {
	flags := flag.NewFlagSet(direction, flag.ContinueOnError)
	flags.SetOutput(errOut)
	dryRun := flags.Bool("dry-run", false, "只显示计划，不修改文件")
	deleteExtra := flags.Bool("delete", false, "删除目标端独有条目，执行前须确认")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("同步命令不接受位置参数")
	}

	configFile, err := config.DefaultPath()
	if err != nil {
		return err
	}
	settings, err := config.Load(configFile)
	if err != nil {
		return errors.New("无法安全读取配置，请先执行 init")
	}
	credentialFile, err := credentials.DefaultPath()
	if err != nil {
		return err
	}
	if inside(credentialFile, settings.Workspace) {
		return errors.New("凭据不能位于同步工作区")
	}
	value, err := credentials.Load(credentialFile, settings.Server)
	if err != nil {
		return errors.New("无法读取登录凭据，请执行 login")
	}

	// 防止同一工具配置同时运行多个同步任务。
	lock := filepath.Join(filepath.Dir(configFile), "sync.lock")
	if err := os.Mkdir(lock, 0700); err != nil {
		return errors.New("同步锁已存在或无法创建；请确认没有其他同步进程")
	}
	defer os.Remove(lock)

	ctx, stop := signal.NotifyContext(
		context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP,
	)
	defer stop()
	client, err := api.New(settings.Server)
	if err != nil {
		return err
	}
	defer client.Close()

	// 每次同步重新确认账号，避免凭据文件中的 UID 与实际账号不一致。
	user, err := client.Me(ctx, value.Token)
	if err != nil {
		return err
	}
	if user.UID != value.UID {
		return errors.New("凭据 UID 与服务器账号不一致，请重新登录")
	}
	fmt.Fprintf(out, "正在扫描 %s，账号 UID %d……\n", direction, user.UID)

	local, err := scanLocal(settings.Workspace)
	if err != nil {
		return err
	}
	remote, err := scanRemote(ctx, client, value.Token)
	if err != nil {
		return err
	}
	source, destination := local, remote
	if direction == "pull" {
		source, destination = remote, local
	}

	var tasks []string
	for relative, item := range source {
		old, exists := destination[relative]
		if exists && old.directory != item.directory {
			return fmt.Errorf("同名路径类型冲突：%q；未执行同步", relative)
		}
		if !exists || (!item.directory && item.version != old.version) {
			tasks = append(tasks, relative)
		}
	}
	sort.Slice(tasks, func(i, j int) bool {
		a, b := source[tasks[i]], source[tasks[j]]
		if a.directory != b.directory {
			return a.directory
		}
		return tasks[i] < tasks[j]
	})

	var deletions []string
	if *deleteExtra {
		deletions = deletionPlan(source, destination)
	}

	var transferBytes int64
	for _, relative := range tasks {
		item := source[relative]
		action := "新增"
		if _, exists := destination[relative]; exists {
			action = "更新"
		}
		if item.directory {
			fmt.Fprintf(out, "创建目录 %q\n", relative)
		} else {
			fmt.Fprintf(out, "%s文件 %q（%d B）\n", action, relative, item.size)
			transferBytes += item.size
		}
	}
	fmt.Fprintf(out, "传输计划：%d 项，传输 %d B。\n", len(tasks), transferBytes)

	for _, relative := range deletions {
		fmt.Fprintf(out, "永久删除 %q\n", relative)
	}
	if *deleteExtra {
		fmt.Fprintf(out, "镜像删除计划：%d 项；删除不可恢复。\n", len(deletions))
	}
	if *dryRun || (len(tasks) == 0 && len(deletions) == 0) {
		return nil
	}

	fmt.Fprint(out, "输入 yes 确认执行：")
	answer, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil || strings.TrimSpace(answer) != "yes" {
		fmt.Fprintln(out, "已取消，未同步文件。")
		return nil
	}

	for _, relative := range tasks {
		if err := ctx.Err(); err != nil {
			return err
		}
		item := source[relative]
		old, exists := destination[relative]

		if item.directory {
			if direction == "push" {
				target, err := localPath(settings.Workspace, relative)
				if err != nil {
					return err
				}
				info, err := os.Lstat(target)
				if err != nil || !info.IsDir() {
					return errors.New("源目录在同步期间变化")
				}
				if err := client.Mkdir(ctx, value.Token, relative); err != nil {
					return err
				}
			} else {
				target, err := localPath(settings.Workspace, relative)
				if err != nil {
					return err
				}
				if err := os.Mkdir(target, 0700); err != nil {
					return err
				}
			}
		} else if direction == "push" {
			target, err := localPath(settings.Workspace, relative)
			if err != nil {
				return err
			}
			file, err := os.Open(target)
			if err != nil {
				return err
			}
			data, readErr := io.ReadAll(io.LimitReader(file, item.size+1))
			file.Close()
			if readErr != nil || int64(len(data)) != item.size ||
				contentVersion(data) != item.version {
				return errors.New("本地源文件在同步期间变化，停止上传")
			}
			version := ""
			if exists {
				version = old.version
			}
			if err := client.Upload(ctx, value.Token, relative, version, data); err != nil {
				return err
			}
		} else {
			data, etag, err := client.Download(ctx, value.Token, relative)
			if err != nil {
				return err
			}
			if etag != `"`+item.version+`"` ||
				contentVersion(data) != item.version {
				return errors.New("远端文件在同步期间变化，停止下载")
			}
			var previous *syncItem
			if exists {
				previous = &old
			}
			if err := saveDownloaded(settings.Workspace, relative, previous, data); err != nil {
				return err
			}
		}
		fmt.Fprintf(out, "完成 %q\n", relative)
	}
	if *deleteExtra {
		if err := executeDeletions(ctx, direction, settings.Workspace,
			client, value.Token, source, destination, deletions, out); err != nil {
			return err
		}
		fmt.Fprintln(out, "本轮镜像同步完成。")
	} else {
		fmt.Fprintln(out, "本轮同步完成；未删除目标端独有文件。")
	}
	return nil
}
