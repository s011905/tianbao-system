# 保密数据填报系统：Docker一键部署

## 开始使用（Windows 11）

1. 安装并启动官方Docker Desktop，等待Docker引擎就绪。需要能下载Docker镜像的网络；本包不包含Docker安装程序、离线镜像或付费服务。
2. 下载仓库ZIP并解压到本机目录，双击 **启动系统.cmd**。也可在PowerShell执行 `./Start.ps1`。
3. 首次构建、建库、配置权限及私有存储需要数分钟；只有输出Ready才代表本机部署成功。随后访问 `http://127.0.0.1:13080/api/tianbao-portal`。
4. 在本机生成的`.env`中查看ADMIN_USERNAME和ADMIN_PASSWORD，管理员登录后在账号管理开通普通用户。密码不会在终端打印。`.env`包含秘密，禁止分享或提交GitHub。

仅需宿主机Docker Desktop、Compose V2和Windows自带PowerShell；宿主机无需安装Node、数据库、Redis或MinIO。运行所有服务需保持主机开机联网。以当前版本默认模板初始化，不导入旧电脑账号或数据。

## 一键脚本负责什么

生成随机密钥与初始密码、构建固定版本平台及业务插件镜像、启动数据库/缓存/私有对象存储、创建业务表与系统字段、动态取得own/all权限范围、配置角色和字段白名单、关闭公开注册、创建私有桶和默认存储、写入首次业务表单、启用业务插件和网关。

已有.env及数据卷会复用，不重置账号密码，不覆盖管理员已发布表单，不自动清理记录。重复执行可完成配置及启动。系统更新前先备份；不要对现有数据执行`docker compose down -v`。

默认端口13000和13080如被占用，首次启动可执行：

```powershell
./Start.ps1 -ProjectName my-tianbao -AdminPort 23000 -GatewayPort 23080
```

该命令使用独立Compose项目及持久卷。已有.env中的配置优先；更改端口请编辑该文件并重启，不能通过换端口误连另一个项目。

## 数据与代码隔离

数据库、私有附件、应用配置分别在Docker命名卷pgdata/files/storage中；实际卷名带项目名前缀。账号和数据不存入源码。`.env`、private目录、备份、日志和导出文件被gitignore与dockerignore排除。插件源码只包含程序，不含原业务表单或凭据。请勿将Docker卷、private或.env手动加入仓库。

Dockerfile固定NocoBase镜像摘要；Compose固定PostgreSQL、Redis、MinIO、Nginx摘要。首次获取可能受镜像仓库网络影响；若拉取失败，先检查网络/官方源，不能静默换未知镜像。镜像许可、Docker Desktop商业使用及相关平台服务条件由使用者核查。本项目未添加开源授权（插件UNLICENSED）。

## 日常操作

```powershell
docker compose ps
docker compose logs --tail 100 app
./Stop.ps1
./Start.ps1
./Backup.ps1
```

ps应显示服务运行；应用初始化过程中可能暂时返回503。Stop只停止容器，不删除数据。Backup暂时停止应用和网关保持一致性，完成后恢复服务；备份包含数据库、附件、表单/审计和.env，存放private/backups，必须私密保管。备份未加密，敏感环境应存到加密磁盘或另行加密。

恢复会替换当前数据库、附件和应用存储，优先在隔离项目验证；需要显式确认：

```powershell
./Restore.ps1 -BackupDirectory './private/backups/备份时间目录'
```

先核对哈希与APP_KEY；恢复失败保持应用停止，排障后再启动。恢复不会自动移植云服务器配置。不要把不同项目的.env直接复制到生产目录。

## 公网接入

默认所有宿主机端口仅绑定127.0.0.1，外部无法直连。用户计划用具有公网IP的自有云服务器：服务器HTTPS反向代理→认证加密隧道→本机13080。服务器系统、域名、证书及隧道方案须明确后配置；本包不会自动申请服务器、购买域名或开放公网。

若通过花生壳：部署主机客户端与管理平台登录同一账号，选择HTTPS网站映射到127.0.0.1:13080；填报者无需安装客户端。代理或通道启用前，在.env设置PUBLIC_HOST为实际域名（不含https://、路径或端口），重新执行Start.ps1并核验网关配置。更换PUBLIC_HOST后需`docker compose exec gateway nginx -t`和`docker compose exec gateway nginx -s reload`；外网反向代理必须保留Host。

代理协议只对指定域名识别为HTTPS，本机HTTP保留。不要信任任意X-Forwarded-Proto或关闭Origin校验；否则可能出现登录来源错误或安全风险。不能把数据库/存储/13000管理端映射公网。接入后手机移动网络实测登录、权限、附件和导出。

## 当前功能

本人记录隔离；管理员表头设计和账号管理；草稿保存、提交锁定、退回重填、删除权限、连续显示序号；汇总导出当前有效字段、账号姓名与最新记录更新时间；专业类型公路/水利/市政/港航，性质自投/其它1/其它2。日期使用日历。详细业务规格见[PRD](docs/PRD.md)。

初始化不创建虚拟业务数据或通用测试账号。管理员和汇总员默认能看到草稿，不把总表理解成仅统计已提交记录。不同机器应使用独立密钥和账号，不能复制原环境密码。

## 验收

执行`scripts/Test-Acceptance.ps1`验证真实登录、两用户隔离、表单、文件、导出与权限。测试在指定新项目中创建明确标记样例；不自动删除数据。验收结果写入private/evidence，禁止上传令牌、正文或账户明文密码。仓库evidence仅允许脱敏摘要。

PRD、源码可公开审查，但本项目当前GitHub仓库为Private；变更可见性由仓库所有者决定。一键部署包不是Docker Desktop安装器，也不包含已部署公网云服务器。

## 保留现有系统：完整迁移模式

需要原账号、密码、填报记录、管理员表头、附件、日志和备份自动出现时，使用单独的完整迁移包，双击其中“恢复完整系统.cmd”；不要用Start.ps1初始化新环境代替迁移。

仓库根目录Restore-FullMigration.ps1提供完整恢复逻辑，需与完整包中的.env、compose.yaml、payload/runtime-volumes.tar.gz、payload-hashes.json、guard-plugin、gateway一起放在同一目录使用。它拒绝覆盖非空卷。该工具不下载或包含任何真实数据快照。

GitHub仅提供代码和恢复工具；现有系统的真实数据及密钥保存在本地敏感完整迁移包中。账号密码以平台哈希恢复并保持原密码有效，不是以明文账号清单分发。详细边界见[完整迁移说明](docs/FULL-MIGRATION.md)。
## 统一填报入口与管理员后台
普通填报人和汇总员访问/admin及旧页面地址时跳转到/api/tianbao-portal，旧菜单/页面结构接口在服务端拒绝，不以隐藏菜单代替权限控制。admin/root从本机新版页面的管理设置→平台管理后台进入原生后台；该按钮仅本机显示，授权30分钟，应用重启后需重新开启。公网网关仍不开放/admin。若原生后台要求登录，请使用管理员身份，普通账号无法读取旧页面配置。此修复未删除旧页面设计和业务数据。

