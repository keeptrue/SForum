# 备份/恢复读写卷：不经 compose run

## 症状

发布安装在更新前的自动备份阶段中断：

```
resolve : lstat /www/docker/SForumV3/.../sforum/apps: no such file or directory
读取容器目录失败：/app/storage/app/attachments
```

deploy.sh 是 fail-closed 的：备份失败即中止，迁移和启动都没跑，数据库没有被改动。

## 根因

备份脚本用一次性容器读附件卷与扩展卷。旧实现走 `compose run --entrypoint tar api`，
而 `deploy/scripts/postgres-common.sh` 组装的 compose 文件集只有
`compose.yaml` + `compose.prod.yaml`，缺 `compose.release.yaml`。少了它，`api`
服务只剩 `compose.yaml` 的 build 段：

```yaml
build:
  context: .
  dockerfile: apps/api/Dockerfile
```

发布安装目录里只有部署资产、没有源码树，于是 compose 在创建容器前先尝试构建，
构建解析 dockerfile 路径时 `lstat <实例目录>/apps` 失败，容器根本没起来，容器里的
tar 自然没跑。报错落在 compose 的 lstat 上，`读取容器目录失败` 只是结果。

## 修复

两处，互为保险：

1. `sforum_configure_compose` 在能解析出发布版本时追加 `compose.release.yaml`
   （版本取自 `SFORUM_VERSION` → `.deployrc` → `VERSION` 文件，统一补 `v` 前缀；
   compose < 2.24.4 不支持 `!reset` 时跳过）。这样 `api` 是发布镜像，不会触发构建。
2. 卷读写改走「命名卷 + 一次性 `docker run -v`」：卷名按 compose 写的
   `com.docker.compose.project` / `.volume` 标签定位，镜像取正在跑的 postgres
   容器镜像（alpine 自带 tar）。备份不再依赖 api 服务的任何配置 —— 被保护的
   服务配置写坏、容器起不来时，备份仍然要能跑。卷名或镜像解析不出来时才退回
   `compose run`。

卷访问失败时把底层错误的第一行带进 `读取容器目录失败：…（<第一行>）`，
避免再次出现「只有结论、没有原因」。

## 验证

- `bash deploy/scripts/postgres-safety_test.sh`：C1a/C1c/C1d/C1e/C1f 覆盖
  「不走 compose run」「发布安装带 release 文件」「源码安装不带」「解析失败退回」
  「失败带出底层错误」。
- 真机复现：在只有部署资产、没有 `apps/` 的实例目录里，旧 compose 文件集执行
  同一 `compose run` 得到上述 lstat；加上 `compose.release.yaml` 后成功启动容器。
  完整 `backup-postgres.sh` 产出的归档中 `assets/attachments.tar` 含卷内真实文件。

## 现场处置

已装实例想立刻放行：把本仓库这三个文件覆盖到实例目录后重跑 `./deploy.sh`
（`deploy/scripts/postgres-common.sh`、`deploy/scripts/postgres-backup-format.sh`、
`deploy/scripts/postgres-safety_test.sh` 只在开发机需要）。bootstrap 下次升级
工具链会覆盖成发布版本，所以这项修复必须随发布一起出去。
