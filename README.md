# StudyBoard · 期末复习工作区

[简体中文](README.md) · [English](README.en.md)

StudyBoard 从 Obsidian Vault 读取复习资料和日程。学习记录保留在 Markdown 和 YAML 中，服务按需扫描，不另建数据库。布局、主题与设置只保存在当前浏览器。首页、规划、目录、阅读和上传都可在没有 AI 的情况下使用。

## 第一次使用

1. 把压缩包解压到自己可写的文件夹，把包内的 `vault-template/` 内容复制为 `StudyVault/`（或从 release 附带的模板库文件夹复制）。双击 `StudyBoard.exe` 指向该目录即可打开浏览器。
2. 用 Obsidian 的「打开本地仓库」选中 `StudyVault`。先在网页首页打开资料，做完题再展开答案，点答案中的链接回到对应知识点；掌握度也可以直接在网页上点选。
3. 课程结构自行搭建：`Templates/` 内有课程、章节、知识点、考试、计划等模板，复制到 `课程/` 目录按需填写。
4. 把 `Templates/考试.md` 复制到课程目录，重命名为「期末考试.md」，填入老师公布的 `date`，例如 `2027-01-08T09:00`。按需填写 `scope: ["一维随机变量", "参数估计"]`，空列表统计全课。
5. 保持程序窗口打开。停止时按 Ctrl+C。再次双击会读取同一份资料。更换程序版本时请保留原来的 StudyVault 并定期备份。

**已有 Vault**　可把文件夹直接拖到程序图标上，或在命令行运行以下命令。使用 `-vault` 时在浏览器打开窗口中显示的网址，默认是 [本地工作区](http://127.0.0.1:7645)。

```powershell
.\StudyBoard.exe -vault "D:\Notes\现有库"
.\StudyBoard.exe -vault "D:\Notes\新复习库" -port 7646
```

## 使用工作区

- 拖动桌面标签到面板边缘拆分，到标签栏合并。目录与 Agent 面板宽度固定（默认 320/390 像素，可在设置中调整默认值），内容面板瓜分剩余空间，拖拽分屏不会挤压目录。工具栏支持并排阅读与重置布局。宽度不超过 720 像素时改用单窗格。
- 目录是一棵真实嵌套树：章节目录显示时去掉数字前缀，`_index`/`_course` 显示为其标题；课程树默认展开，`Inbox/DDL/规划/Templates` 等工作目录归拢到底部折叠区。概念笔记的图标按掌握度着色（红=未学，琥珀=初识，紫蓝=理解，绿=掌握/熟练），悬停可看档位。支持按文件和路径搜索，命中分支自动展开。
- 规划页顶部是整月日历：到期按状态着色（逾期红、今天描边、考试专属徽标），点某天可让下方时间线只看那天。首页和规划里的条目点击即打开源笔记；页面显示时按设置中的间隔自动刷新（默认 1 分钟，切回页面立即刷新），无需手动操作。
- 阅读页面包屑有编辑按钮：进入编辑器修改整篇 Markdown，Ctrl+S 或「保存」写回；文件在 Obsidian 等处被改动时会拒绝保存并提示重新打开，不会覆盖他人修改。知识点笔记的页头有 0–4 掌握度步进器，点击即存，统计即时更新。
- 上传、拖入、拍照或粘贴的文件进入 `Inbox/YYYY-MM-DD/`。单次上传请求上限 64 MiB，同名自动编号。移除对话中的附件不会删除原件。上传不触发模型。
- 顶栏齿轮打开设置面板：主题（跟随系统/浅色/深色）、自动刷新间隔、目录宽度、日历周起始、编辑字号。设置与布局保存在当前浏览器。

## 库协议

`_course.md` 定义课程，`_index.md` 定义章节。子笔记可继承课程、章节，或在 frontmatter 中写 `course` 与 `chapter`。每门课建议使用唯一的 name。知识点 `type: concept` 的 `mastery` 取 0 至 4，留空为未评估；已掌握数按 3 或 4 统计，分母包括未评估的知识点。计划进度按勾选任务数计算。看板不回写进度、逾期标记和倒计时。

- `type: plan`、`daily`、`deadline`、`assignment` 收录任务。其他笔记可用 `#todo` 加入规划，`#local` 只留在原文。任务示例见库内「使用指南」。
- 日期字段包括考试的 `date`、截止事项的 `due`、展示的 `present_at`。只填年月日表示全天，带时间的截止事项按具体时刻计算。完成时写 `status: done`。
- `type: resource` 可标记速查表、自测等资料。模板、Inbox 等目录默认不参与统计，仍然可以打开。
- 在 Vault 根目录的 `protocol.config.yaml` 中把新类型映射到已有视图。以下示例让实验报告使用自定义截止字段。新增一种全新的界面仍需修改代码。

```yaml
types:
  lab: {view: deadline, date_field: report_at, collect_tasks: true}
```

## Agent

点击工具栏的 Agent 与复习助手对话：讲解概念、解题、检查步骤都在同一个入口，优先依据 Vault 资料并标注出处。用 @ 搜索章节目录、笔记或文件，输入 `@条件概率#定义` 或 `@讲义.pdf#2` 再选匹配项；一次最多引用 12 项，引用课程内文件会自动把对话绑定到该课程。可在输入框粘贴题目截图或用相机按钮选择图片。

会话按课程目录延续：选择课程范围后，助手在课程目录内运行，后续提问通过 `--continue` 接续同一会话——新建对话才会开新线程。页面刷新清空界面对话，重启服务使旧会话凭证失效。

| 启动参数 | 运行方式 |
| --- | --- |
| `-agent herdr` | 默认。需要 PATH 中可用的 hc，以及 `~/.config/herdr-core/templates/`（Windows 为 `%APPDATA%\herdr-core\templates\`）里安装的角色模板；仓库 `hc-templates/` 提供参考副本。 |
| `-agent off` | 关闭模型请求，保留资料、上传与掌握度编辑功能。 |
| `-agent-write` | 额外开放「资料整理」「复习维护」，这两个角色以可写工具运行，可能修改文件。 |

角色就是 hc 模板（文件态，可自行增改）：`command:` 首词为 `pi` 的模板走专属 rpc 适配（流式、结构化中止），其余后端经 hc 原生 run/send 驱动。agent 进程全部由 hc 托管，StudyBoard 重启后自动重连。开启 `-agent-write` 时角色下拉框才出现可写角色。回答与引用请自行核对；需要整理时请明确说明改动范围并先备份。

## 手机访问

默认仅限本机。若要从同一可信局域网访问，需准备与电脑私网 IPv4 匹配、且手机已信任的 HTTPS 证书，私钥和证书放在 Vault 外。以下为示例，替换成实际地址与路径。

```powershell
.\StudyBoard.exe -vault ".\StudyVault" -listen <局域网IP> -cert "<证书目录>\cert.pem" -key "<证书目录>\key.pem"
```

在手机浏览器打开终端显示的 HTTPS 地址。

## 源码构建

需要 Go 1.25 或更新版本、Node.js 24 和 npm。在项目根目录运行以下命令。

```powershell
npm --prefix web ci
npm --prefix web run build
go test ./...
go build -trimpath -ldflags="-s -w" -o StudyBoard.exe ./cmd/studyboard
```

Go 侧保持 `gofmt`、`go vet`、`go test` 全绿。前端、PDF 支持文件、Vault 模板与角色模板都嵌入 Go 程序，部署无需 Node.js 或 Go。

## 隐私

构建产物 `assets/web/dist/`、个人学习资料与运行时数据通过 `.gitignore` 排除在版本库之外；`vault-template` 只包含通用模板与一个可删除的中性示例课程。
