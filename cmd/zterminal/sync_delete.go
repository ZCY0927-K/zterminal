package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"zecery.local/zterminal/internal/api"
)

func deletionPlan(source, destination map[string]syncItem) []string {
	var result []string
	for relative := range destination {
		if _, exists := source[relative]; !exists {
			result = append(result, relative)
		}
	}
	// 子条目必须先于父目录删除。
	sort.Slice(result, func(i, j int) bool {
		a, b := strings.Count(result[i], "/"), strings.Count(result[j], "/")
		if a != b {
			return a > b
		}
		return result[i] < result[j]
	})
	return result
}

func sameSnapshot(a, b map[string]syncItem) bool {
	if len(a) != len(b) {
		return false
	}
	for relative, item := range a {
		other, exists := b[relative]
		if !exists || item.directory != other.directory {
			return false
		}
		if !item.directory &&
			(item.version != other.version || item.size != other.size) {
			return false
		}
	}
	return true
}

func removeLocalPlanned(root, relative string, old syncItem) error {
	target, err := localPath(root, relative)
	if err != nil {
		return err
	}
	info, err := os.Lstat(target)
	if err != nil {
		return errors.New("本地待删除条目已变化或无法检查")
	}
	if info.IsDir() != old.directory {
		return errors.New("本地待删除条目类型已变化")
	}

	if !old.directory {
		if !info.Mode().IsRegular() || info.Size() != old.size {
			return errors.New("本地待删除文件已变化")
		}
		file, err := os.Open(target)
		if err != nil {
			return err
		}
		data, readErr := io.ReadAll(io.LimitReader(file, old.size+1))
		file.Close()
		if readErr != nil || int64(len(data)) != old.size ||
			contentVersion(data) != old.version {
			return errors.New("本地待删除文件版本已变化，停止删除")
		}
	}
	// 对目录只允许删除空目录，不使用 RemoveAll。
	return os.Remove(target)
}

func executeDeletions(
	ctx context.Context, direction, root string,
	client *api.Client, token string,
	source, destination map[string]syncItem,
	paths []string, out io.Writer,
) error {
	for _, relative := range paths {
		if err := ctx.Err(); err != nil {
			return err
		}

		// 删除前确认源端没有变化。
		var current map[string]syncItem
		var err error
		if direction == "push" {
			current, err = scanLocal(root)
		} else {
			current, err = scanRemote(ctx, client, token)
		}
		if err != nil {
			return err
		}
		if !sameSnapshot(source, current) {
			return errors.New("源端在同步期间变化，删除阶段已停止")
		}

		old, exists := destination[relative]
		if !exists {
			return errors.New("删除计划与目标快照不一致")
		}
		if direction == "push" {
			if old.directory {
				err = client.DeleteEmptyDirectory(ctx, token, relative)
			} else {
				err = client.DeleteFile(ctx, token, relative, old.version)
			}
		} else {
			err = removeLocalPlanned(root, relative, old)
		}
		if err != nil {
			return fmt.Errorf("删除 %q 失败，停止后续操作：%w", relative, err)
		}
		fmt.Fprintf(out, "已删除 %q\n", relative)
	}
	return nil
}
