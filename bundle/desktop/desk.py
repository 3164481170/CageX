"""A single-click desktop for the fixed 1600×960 CageX display.

The base image has GTK 3 and librsvg via Chromium and PCManFM, but no
PyGObject. Bind only the GTK calls used by this small launcher.
"""
import ctypes as c
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import time

gtk = c.CDLL("libgtk-3.so.0")
svg = c.CDLL("librsvg-2.so.2")
ptr, string, num = c.c_void_p, c.c_char_p, c.c_int
callback = c.CFUNCTYPE(num, ptr)


def bind(lib, name, result, *args):
    f = getattr(lib, name)
    f.restype, f.argtypes = result, args
    return f


def fn(name, result, *args):
    return bind(gtk, "gtk_" + name, result, *args)


def vector(source):
    data = source.encode()
    handle = bind(svg, "rsvg_handle_new_from_data", ptr, string, c.c_size_t, ptr)(data, len(data), None)
    if not handle:
        raise ValueError("invalid SVG")
    pix = bind(svg, "rsvg_handle_get_pixbuf", ptr, ptr)(handle)
    unref(handle)
    if not pix:
        raise ValueError("invalid picture")
    image = fn("image_new_from_pixbuf", ptr, ptr)(pix)
    unref(pix)
    return image


def tile(color, detail):
    return vector(f'<svg xmlns="http://www.w3.org/2000/svg" width="52" height="52" viewBox="0 0 52 52">'
                  f'<rect x="2" y="3" width="48" height="48" rx="12" fill="#061720" opacity=".45"/>'
                  f'<rect x="2" y="1" width="48" height="48" rx="12" fill="{color}"/>{detail}</svg>')


def installed_icon(name):
    return fn("image_new_from_file", ptr, string)(f"/usr/share/icons/hicolor/48x48/apps/{name}.png".encode())


def label(text):
    return fn("label_new", ptr, string)(text.encode())


def message(title, info):
    dialog = fn("message_dialog_new", ptr, ptr, num, num, num, string, string)(
        window, 3, 0, 0, b"%s", info.encode())
    fn("dialog_add_button", ptr, ptr, string, num)(dialog, "知道了".encode(), -5)
    fn("window_set_title", None, ptr, string)(dialog, title.encode())
    fn("dialog_run", num, ptr)(dialog)
    fn("widget_destroy", None, ptr)(dialog)


home = Path.home()
projects = home / "Projects"
projects.mkdir(exist_ok=True)
desktop = shutil.which("claude-desktop")
cli = shutil.which("claude")
terminal = ["xterm", "-fa", "monospace", "-fs", "13", "-bg", "#0b1822", "-fg", "#dcfce7"]
help_text = ("单击左侧图标即可打开应用。底部任务栏可切换窗口。\n\n"
             + ("Claude Code 打开图形编程界面。登录后选择“我的项目”\n对应的 /home/cage/Projects 文件夹。\n"
                if desktop else "当前是基础版，未安装 Claude 桌面应用。\n如需安装，请在管理页停止实例，选完整版并保存后启动。\n")
             + "“我的项目”中的文件会随当前实例保留。\n关闭浏览器标签页后，可从管理页重新打开桌面。")
callbacks, pending, last = [], [], {}


def launch(name, command):
    if time.monotonic() - last.get(name, -10) < 1.2:
        return
    last[name] = time.monotonic()
    if not command:
        message("使用帮助", help_text)
        return
    try:
        log = tempfile.TemporaryFile()
        proc = subprocess.Popen(command, cwd=projects, stdin=subprocess.DEVNULL,
                                stdout=subprocess.DEVNULL, stderr=log, start_new_session=True)
    except OSError:
        message(name, "应用未能启动。请在 CageX 管理页核对当前实例和版本。")
        return
    pending.append((name, proc, log))


@callback
def check_apps(_):
    for entry in pending.copy():
        name, proc, log = entry
        status = proc.poll()
        if status is None:
            continue
        pending.remove(entry)
        details = os.pread(log.fileno(), 32768, 0).lower()
        log.close()
        if status and status not in (-15, -2):
            if b"sandbox" in details or b"failed to move to new namespace" in details:
                message(name, f"{name} 未能打开。\nDocker 限制了应用沙箱，重新下载无法解决。\n请使用电脑本机的应用，或联系管理员检查容器配置。")
            else:
                message(name, f"{name} 意外退出。\n请检查应用是否已安装，或在管理页查看运行记录。")
    return 1


def shortcut(name, image, command, tip):
    button = fn("button_new", ptr)()
    box = fn("box_new", ptr, num, num)(1, 6)
    add(box, image)
    add(box, label(name))
    add(button, box)
    fn("widget_set_tooltip_text", None, ptr, string)(button, tip.encode())
    fn("widget_set_size_request", None, ptr, num, num)(button, 132, 100)
    put(canvas, button, 22, 18 + len(callbacks) * 110)

    @callback
    def clicked(_):
        launch(name, command)
        return 0

    callbacks.append(clicked)
    bind(gtk, "g_signal_connect_data", c.c_ulong, ptr, string, callback, ptr, ptr, num)(
        button, b"clicked", clicked, None, None, 0)


unref = bind(gtk, "g_object_unref", None, ptr)
put = fn("fixed_put", None, ptr, ptr, num, num)
add = fn("container_add", None, ptr, ptr)
fn("init", None, ptr, ptr)(None, None)
window = fn("window_new", ptr, num)(0)
fn("window_set_title", None, ptr, string)(window, b"CageX Desktop")
fn("window_set_type_hint", None, ptr, num)(window, 7)  # GDK_WINDOW_TYPE_HINT_DESKTOP
for prop, value in [("decorated", 0), ("skip_taskbar_hint", 1), ("skip_pager_hint", 1), ("keep_below", 1)]:
    fn("window_set_" + prop, None, ptr, num)(window, value)
fn("window_move", None, ptr, num, num)(window, 0, 0)
canvas = fn("fixed_new", ptr)()
add(window, canvas)
style = fn("css_provider_new", ptr)()
fn("css_provider_load_from_data", num, ptr, string, c.c_ssize_t, ptr)(style, b"""
#desk button { background: transparent; border: 1px solid transparent; border-radius: 14px;
    box-shadow: none; padding: 6px; color: white; text-shadow: 0 1px 3px #05171f; font: 16px Sans; }
#desk button:hover, #desk button:focus { background: rgba(195,239,255,.13); border-color: rgba(255,255,255,.24); }
#desk button:active { background: rgba(195,239,255,.25); }
""", -1, None)
fn("widget_set_name", None, ptr, string)(canvas, b"desk")
screen = bind(gtk, "gdk_screen_get_default", ptr)()
fn("style_context_add_provider_for_screen", None, ptr, ptr, num)(screen, style, 600)
put(canvas, vector(Path(__file__).with_name("horizon.svg").read_text()), 0, 0)

if desktop:
    shortcut("Claude Code", tile("#df714e", '<path d="M17 18l-8 7 8 7m18-14 8 7-8 7M30 13l-8 24" fill="none" stroke="#fff9ed" stroke-width="3.5" stroke-linecap="round" stroke-linejoin="round"/>'),
             [desktop, "claude://code/new?source=desktop_action"], "打开 Claude Desktop 的图形编程界面")
    shortcut("Claude", installed_icon("claude-desktop"), [desktop], "打开 Claude 桌面应用")
shortcut("我的项目", vector('<svg xmlns="http://www.w3.org/2000/svg" width="52" height="52"><path fill="#dc963e" d="M2 14q0-5 5-5h12l5 5h21q5 0 5 5v19H2z"/><rect x="6" y="16" width="40" height="16" rx="3" fill="#fff6de"/><rect x="1" y="20" width="50" height="25" rx="5" fill="#ffcb72"/></svg>'),
         ["pcmanfm", str(projects)], "打开项目文件夹")
shortcut("浏览器", installed_icon("chromium"), ["chromium"], "打开 Chromium 浏览器")
shortcut("个人文件", tile("#5097ed", '<path d="M10 24L26 10l16 14h-4v14h-9V27h-6v11h-9V24z" fill="white"/>'),
         ["pcmanfm", str(home)], "打开个人文件夹")
if cli:
    shortcut("Code 命令行", tile("#363541", '<path d="M11 17l9 8-9 8m12 0h14" stroke="#ffa17d" stroke-width="4" fill="none"/>'),
             terminal + ["-T", "Claude Code CLI", "-hold", "-e", cli], "在终端里运行 Claude Code")
shortcut("终端", tile("#213846", '<path d="M11 17l9 8-9 8m12 0h14" stroke="#aeffdd" stroke-width="4" fill="none"/>'),
         terminal + ["-T", "CageX Projects"], "打开项目终端")
shortcut("使用帮助", tile("#218d8d", '<path d="M18 19a8 7 0 1 1 12 6q-4 2-4 5" stroke="white" fill="none" stroke-width="4" stroke-linecap="round"/><circle cx="26" cy="38" r="2.5" fill="white"/>'),
         None, "查看桌面操作说明")
bind(gtk, "g_timeout_add", num, num, callback, ptr)(500, check_apps, None)
fn("window_set_focus", None, ptr, ptr)(window, None)
fn("widget_show_all", None, ptr)(window)
fn("main", None)()
