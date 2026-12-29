# Zecery Terminal
 
Go 编写的 CodeRepo 命令行客户端。
不是 Git 客户端，不提供远程终端或代码执行。
 
## 构建
 
需要 Go 1.23 或兼容版本：
 
    go test ./...
    go vet ./...
    go build -o bin/zterminal ./cmd/zterminal
 
## 初始化
 
--dir 直接指定同步工作目录，父目录必须存在：
 
    zterminal init --dir "$HOME/zcyk124/zterminal/coderepo"
    zterminal config
    zterminal login
    zterminal quota
 
默认服务器为 https://zcyk124.zecery.top。
初始化不会联网，不会自动同步。
 
## 单向同步
 
    zterminal push --dry-run
    zterminal push
 
    zterminal pull --dry-run
    zterminal pull
 
push 从本地同步到服务器；pull 从服务器同步到本地。
内容相同的文件跳过。执行前展示计划，需要输入 yes 确认。
仅扫描配置工作目录，不扫描上层源码或备份。
 
## 镜像删除
 
默认保留目标端独有文件。
 
    zterminal push --dry-run --delete
    zterminal push --delete
 
    zterminal pull --dry-run --delete
    zterminal pull --delete
 
--delete 会永久删除目标端独有条目。
必须检查全部清单，不要将空源目录误当成正常源目录。
传输成功后才进入删除阶段；源端变化时停止删除。
删除文件检查版本，目录仅在确认为空时删除。
 
## 认证与配置
 
默认目录为 ~/.config/zterminal/，遵守 XDG_CONFIG_HOME：
 
- config.json：服务器和工作区配置
- credentials.json：服务器绑定的 JWT，文件权限为 600
- sync.lock：同步任务锁
 
这些文件不应放进同步工作区，也不要分享或提交凭据。
登录提交的密码按主站协议进行首尾空白处理和 SHA-256 编码。
密码摘要同样是敏感凭据，不能公开。
 
    zterminal logout
 
logout 只删除本机凭据，不撤销服务器 JWT。
JWT 过期或被撤销时需要重新登录。
 
## 中断和限制
 
- 单次同步不是整体事务，已完成的修改不会自动回滚。
- 中断后重新运行 --dry-run，检查当前计划，再继续。
- 进程异常退出可能留下 sync.lock。确认没有其他同步进程后，
  只使用 rmdir 删除这个空锁目录；不要递归删除配置目录。
- 下载异常退出可能留下 .zterminal-download-* 临时文件。
  继续同步前应检查、备份并移出工作区，避免把它上传。
- 同步期间不要让其他程序修改工作区。
- 首版单文件处理上限为 64 MiB，上传还受服务端单文件、
  总空间配额及 Nginx 请求体上限约束。
- 符号链接、特殊文件、多重硬链接和同名文件/目录类型冲突不支持。
- 当前没有独立 status 命令，使用 push/pull --dry-run 查看计划。
