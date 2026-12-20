# StudyBoard · 期末复习工作区

StudyBoard 从 Obsidian Vault 读取复习资料和日程。学习记录保留在 Markdown 和 YAML 中，服务按需扫描，不另建数据库。布局和最近阅读只保存在当前浏览器。首页、规划、目录、阅读和上传都可在没有 AI 的情况下使用。

## 第一次使用

1. 把 Windows 压缩包解压到自己可写的文件夹。双击 `StudyBoard.exe`，程序会在旁边新建 `StudyVault` 并打开浏览器。已有同名文件夹时会直接读取，不向其中补写模板。
2. 用 Obsidian 的“打开本地仓库”选中 `StudyVault` 文件夹。先在网页首页打开「综合自测」，做完再展开答案，点答案中的链接回到对应知识点。在 Obsidian 里记录错因和掌握度。
3. 课程目录中有 8 章、31 个知识点、公式速查、8 道综合题和 7 项建议任务。内容按通用本科范围编写，题目为自编，尚未按你的课程大纲校准。复习安排未预设日期，掌握度留空。
4. 把 `Templates/考试.md` 复制到课程目录，重命名为「期末考试.md」，填入老师公布的 `date`，例如 `2027-01-08T09:00`。按需填写 `scope: ["一维随机变量", "参数估计"]`，空列表统计全课。正文自由编写，`{{title}}` 可手动替换，或用 Obsidian 模板功能插入。
5. 保持程序窗口打开。停止时按 Ctrl+C。再次双击会读取同一份资料。更换程序版本时请保留原来的 StudyVault 并定期备份。

**已有 Vault**　可把一个文件夹直接拖到程序图标上，或在 PowerShell 中运行以下命令。使用 `-vault` 时在浏览器打开窗口中显示的网址，默认是 [本地工作区](http://127.0.0.1:7645)。`-init` 只允许创建新目录。

```powershell
.\StudyBoard.exe -vault "D:\Notes\现有库"
.\StudyBoard.exe -init -vault "D:\Notes\新复习库" -port 7646
```

## 使用工作区

- 拖动桌面标签到面板边缘拆分，到标签栏合并。工具栏支持并排阅读、最大化与重置布局。宽度不超过 720 像素时改用单窗格。
- 目录支持按文件和路径搜索。可读 Markdown、公式、折叠答案、常见图片和 PDF。点击 `[[条件概率#定义]]` 跳到标题，点击 `[[讲义.pdf#page=2|讲义第 2 页]]` 跳到页码。文件重名时请使用完整的 Vault 相对路径。未实现全部 Obsidian 插件语法。
- 首页和规划里的任务会打开源笔记。在 Obsidian 勾选或编辑，点击刷新即可重读。页面显示时约每分钟重新扫描，也会在切回页面时刷新。日期按服务所在电脑的本地时间计算。单篇 Markdown 超过 4 MiB 时跳过统计。
- 上传、拖入、拍照或粘贴的文件进入 `Inbox/YYYY-MM-DD/`。单次上传请求上限 64 MiB，同名自动编号。移除对话中的附件不会删除原件。上传不触发模型。PPT 等原件可下载，阅读版使用 PDF。

## 库协议

`_course.md` 定义课程，`_index.md` 定义章节。子笔记可继承课程、章节，或在 frontmatter 中写 `course` 与 `chapter`。每门课建议使用唯一的 name。知识点 `type: concept` 的 `mastery` 取 0 至 4，留空为未评估。已掌握数按 3 或 4 统计，分母包括未评估的知识点。计划进度按勾选任务数计算。看板不回写进度、逾期标记和倒计时。

- `type: plan`、`daily`、`deadline`、`assignment` 收录任务。其他笔记可用 `#todo` 加入规划，`#local` 只留在原文。任务示例见库内「使用指南」。
- 日期字段包括考试的 `date`、截止事项的 `due`、展示的 `present_at`。只填年月日表示全天，带时间的截止事项按具体时刻计算。完成时写 `status: done`。
- `type: resource` 可标记速查表、自测等资料。模板、Inbox 等目录默认不参与统计，仍然可以打开。
- 在 Vault 根目录的 `protocol.config.yaml` 中把新类型映射到已有视图。以下示例让实验报告使用自定义截止字段。新增一种全新的界面仍需修改代码。

```yaml
types:
  lab: {view: deadline, date_field: report_at, collect_tasks: true}
```

## Agent

点击工具栏的 Agent，选择「学习问答」或「解题」。用 @ 搜索章节目录、笔记或文件。输入 `@条件概率#定义` 或 `@讲义.pdf#2`，再选匹配项。一次最多引用 12 项。可在输入框粘贴题目截图或用相机按钮打开设备的图片选择器。发送后等待本轮回复，追问沿用同一线程。新对话可更换角色。刷新页面会清空页面对话，重启服务会使旧会话凭证失效。

| 启动参数 | 运行方式 |
| --- | --- |
| `-agent herdr` | 默认。需要 PATH 中可用的 hc 与已配置的 Codex CLI。通过 hc exec 调用 Codex。 |
| `-agent codex` | 显式使用本机已登录的 Codex CLI。无需 hc。 |
| `-agent off` | 关闭模型请求，保留资料和上传功能。 |
| `-agent-write` | 额外开放「资料整理」「复习维护」，这两个角色以 workspace-write 运行，可能修改文件。 |

示例命令可在程序所在文件夹运行。第二行仅用于明确允许 Agent 写入的场景。

```powershell
.\StudyBoard.exe -agent codex
.\StudyBoard.exe -agent codex -agent-write
```

程序不捆绑模型、Codex CLI 或 Herdr。默认模式失败不会自动切换。Windows 若出现 Herdr 启动权限错误 1314，可显式选择直连。角色模板在 `core/templates/` 中，构建时嵌入。后端读取角色正文，通过固定命令传入提示词并解析 Codex JSON 事件，不依赖交互式终端抓取。尚未接入 hc run 的原生交互式模板。

**使用范围**　学习问答按提示词只查 Vault，解题允许结合数学推导。这是行为约定，read-only 限制写入，无法保证进程只读取 Vault。对话、图片和工具读取的内容可能发送到所配置的模型，CLI 也可能保存历史。仅使用可信的库和允许发送的内容。PNG、JPEG、WebP 直接作为图片传入。其他文件传递路径，能否解析或生成 PDF 取决于本地工具。请核对回答及引用。需要整理时请明确说明改动范围并先备份。

## 手机访问

默认仅限本机。若要从同一可信局域网访问，需准备与电脑私网 IPv4 匹配、且手机已信任的 HTTPS 证书，私钥和证书放在 Vault 外。以下为示例，替换成实际地址与路径。

```powershell
.\StudyBoard.exe -vault ".\StudyVault" -listen 192.168.1.8 -cert "D:\TLS\cert.pem" -key "D:\TLS\key.pem" -agent off
```

在手机浏览器打开终端显示的 HTTPS 地址。用户名为 `study`，密码每次启动时随机生成并显示在本机终端。登录者能读取整个可见库并上传，若启用 Agent 也能调用相应角色。仅限个人设备，不要把端口开放到公网。手机端与电脑端读取同一文件夹，页面布局各自独立。

## 源码构建

需要 Go 1.25 或更新版本、Node.js 24 和 npm。在项目根目录运行以下命令。

```powershell
npm --prefix web ci
npm --prefix web run build
go build -trimpath -ldflags="-s -w" -o StudyBoard.exe .
```

前端、PDF 支持文件、Vault 模板与角色模板都嵌入 Go 程序。部署无需 Node.js 或 Go。个人学习资料、验证脚本和构建产物留在项目版本管理之外。
