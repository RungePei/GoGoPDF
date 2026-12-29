// The English sample the window opens on the first launch after an
// installation. Regenerate with:
//   typst compile --ignore-system-fonts app/sample-en.typ app/sample-en.pdf
// The Chinese twin is sample-zh-Hans.typ; keep the two in sync.
#let ink = rgb("#162b43")
#let muted = rgb("#465d74")
#let accent = rgb("#1a61a4")

#set page(
  paper: "a5",
  margin: (x: 17mm, top: 20mm, bottom: 16mm),
  footer: align(right, text(size: 9pt, fill: muted, context counter(page).display("1"))),
)
#set text(font: "Libertinus Serif", size: 11.5pt, fill: ink)
#set par(leading: 0.62em)
#show heading.where(level: 1): set text(size: 24pt, weight: "bold")
#show heading.where(level: 2): set text(size: 13pt, weight: "bold")
#show link: set text(fill: accent)
#let item(body) = block(above: 3.4mm, below: 3.4mm)[
  #body
]

= GoGoPDF <first>

#text(size: 13pt, fill: muted)[A native desktop PDF reader]
#v(3mm)
#line(length: 100%, stroke: 0.65pt + rgb("#bdcbd9"))
#v(3mm)

Thank you for trying GoGoPDF. This sample opened on your first launch, and it
is itself a PDF you can try every feature on.

#item[*Open any local PDF* \
Double-click a PDF associated with GoGoPDF, drop a file on the window, press
`Ctrl`+`O` (`Cmd`+`O` on macOS), or pick one from the *Files* panel. A
second launch hands its file to the window that is already running.]

#item[*Navigate* \
Type a page number in the toolbar to jump. Zoom with the buttons, the
percentage field or `Ctrl`+wheel; fit the page or the width; show one, two or
three pages per row; rotate clockwise.]

#item[*Find text* \
Press `Ctrl`+`F` and every match is listed with the text around it, arriving
a page at a time. `Aa` matches case, `.*` treats the query as a regular
expression. Try it: search this sample for “split”.]

#item[*Sidebar panels* \
The icon rail at the left opens *Files*, *Recent files*, *Find*,
*Document outline* and *Page thumbnails*. Hide a page from the
thumbnails and bring it back from the panel's title.]

#item[*Read on* \
#link(<more>)[Continue to the second page →]]

#pagebreak()

= Read your way <more>

#item[*Split view* \
Choose *Split view* on the toolbar to read beside a second pane with its
own scroll, zoom and selection. Right-click a tab to open it there, and drag
the divider to resize the panes.]

#item[*Select, copy and links* \
Drag over text to select it and press `Ctrl`+`C` to copy, where the document
permits. Internal links jump inside the file — #link(<first>)[like this one,
back to page one] — and web links open in your browser:
#link("https://github.com/egoist/mygo")[the MyGo project].]

#item[*Passwords* \
An encrypted file asks for its password; set *Remember password* to skip
the question next time. Right-click a file in the *Files* panel for
*Remove password…*, which rewrites the file without encryption.]

#item[*Resume and session restore* \
A file opens where you last left it, and the next launch reopens the window
as you closed it: the tabs, the split view, the panels and their layout.]

#item[*Make it yours* \
Switch light and dark appearance, invert page colors, pick an accent color,
choose the language — English or Simplified Chinese — and set GoGoPDF as the
default PDF application in Settings. Updates are checked against GitHub
automatically.]

#item[*This sample* \
It opened once, on the first launch after the installation, and will not
open again. The window now starts with your own files.]
