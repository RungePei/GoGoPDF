// The Simplified Chinese sample the window opens on the first launch after
// an installation, chosen when the application's language is Chinese.
// Regenerate with:
//   typst compile --font-path "C:\Windows\Fonts" app/sample-zh-Hans.typ app/sample-zh-Hans.pdf
// The English twin is sample-en.typ; keep the two in sync.
#let ink = rgb("#162b43")
#let muted = rgb("#465d74")
#let accent = rgb("#1a61a4")

#set page(
  paper: "a5",
  margin: (x: 17mm, top: 20mm, bottom: 16mm),
  footer: align(right, text(size: 9pt, fill: muted, context counter(page).display("1"))),
)
#set text(font: ("Noto Sans SC", "Libertinus Serif"), size: 11.5pt, fill: ink)
#set par(leading: 0.62em)
#show heading.where(level: 1): set text(size: 24pt, weight: "bold")
#show heading.where(level: 2): set text(size: 13pt, weight: "bold")
#show link: set text(fill: accent)
#let item(body) = block(above: 3.4mm, below: 3.4mm)[
  #body
]

= GoGoPDF <first>

#text(size: 13pt, fill: muted)[原生桌面 PDF 阅读器]
#v(3mm)
#line(length: 100%, stroke: 0.65pt + rgb("#bdcbd9"))
#v(3mm)

感谢试用 GoGoPDF。这份示例仅在安装后的首次启动时打开，它本身也是一份
PDF，你可以直接在上面试用每一项功能。

#item[*打开任意本地 PDF* \
双击已关联 GoGoPDF 的 PDF 文件、把文件拖到窗口上、按 `Ctrl`+`O`（macOS 上
为 `Cmd`+`O`），或在*文件*面板中选择。再次启动时，文件会交给已经在运行
的窗口。]

#item[*浏览文档* \
在工具栏输入页码即可跳转。用按钮、百分比输入框或 `Ctrl`+滚轮缩放；按页面
或按宽度适应；每行显示一页、两页或三页；顺时针旋转视图。]

#item[*查找文本* \
按 `Ctrl`+`F`，文档中的每一处匹配都会连同上下文一起列出，并在扫描过程中
逐页到达。`Aa` 区分大小写，`.*` 将查询按正则表达式处理。试一试：在本文
搜索“分屏”。]

#item[*侧栏面板* \
左侧图标栏可打开*文件*、*最近文件*、*查找*、*文档大纲*和*页面
缩略图*。在缩略图面板中隐藏一页，再从面板标题处把它找回来。]

#item[*继续阅读* \
#link(<more>)[转到第二页 →]]

#pagebreak()

= 按你的方式阅读 <more>

#item[*分屏视图* \
在工具栏选择*分屏视图*，在页面旁打开第二个阅读窗格，它有独立的滚动、
缩放和文本选择。右键标签页可选择在其中打开，拖动分隔条可调整两个窗格。]

#item[*选择、复制与链接* \
在文本上拖动即可选择并按 `Ctrl`+`C` 复制（以文档权限为准）。文档内部链
接会在文件内跳转——#link(<first>)[比如这个，回到第一页]——网页链接则交
给浏览器打开：#link("https://github.com/egoist/mygo")[MyGo 项目]。]

#item[*密码* \
加密文件会请求密码；勾选*记住密码*，下次直接打开。在*文件*面板中右
键文件可选择*移除密码…*，将文件改写为不再加密的版本。]

#item[*续读与会话恢复* \
文件会在上次阅读的位置打开；下一次启动会按你关闭时的样子恢复窗口：标签
页、分屏视图、面板及其布局。]

#item[*个性化* \
切换浅色与深色外观、反转页面颜色、挑选主题色、选择语言——English 或
简体中文——并在设置中把 GoGoPDF 设为默认 PDF 应用。更新会自动对照
GitHub 检查。]

#item[*关于这份示例* \
它只在安装后的首次启动时打开一次，之后不再出现，窗口将直接从你自己的文
件开始。]
