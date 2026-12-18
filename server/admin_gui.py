# coding: utf-8
"""
大面聊天 · Go 服务管理端（Python tkinter，仅标准库）

功能：设置端口（写入 server\\wxadmin.json）、配置 Web 后台超级管理员、启停/重启
wechatweb.exe、打开用户站与管理后台；关闭窗口最小化到系统托盘。

拉起 wechatweb.exe 时设置环境变量：
  WX_LISTEN=0.0.0.0:<userPort>
  WX_ADMIN_LISTEN=127.0.0.1:<adminPort>
  WX_SHUTDOWN_TOKEN=<随机令牌，用于请求优雅停止>
"""

import ctypes
import http.client
import json
import math
import os
import queue
import re
import secrets
import socket
import struct
import subprocess
import sys
import tempfile
import threading
import time
import urllib.error
import urllib.request
import webbrowser
from pathlib import Path

try:
    import tkinter as tk
    from tkinter import ttk, messagebox
except ImportError:
    if sys.stderr:
        sys.stderr.write("错误：当前 Python 缺少 tkinter 组件，请安装带 Tcl/Tk 的 Python 3。\n")
    sys.exit(1)

# 路径按脚本位置推导，不硬编码中文绝对路径
def _app_base_dir():
    if getattr(sys, "frozen", False):
        return Path(sys.executable).resolve().parent
    return Path(__file__).resolve().parent


BASE_DIR = _app_base_dir()
ROOT_DIR = BASE_DIR.parent
CONFIG_FILE = BASE_DIR / "wxadmin.json"
LOG_DIR = BASE_DIR / "logs"
LOG_FILE = LOG_DIR / "console.log"
GUI_ERROR_LOG = LOG_DIR / "gui_error.log"
EXE_FILE = BASE_DIR / "wechatweb.exe"
ADMIN_ACCOUNTS_FILE = BASE_DIR / "Data" / "config" / "admin_accounts.json"
ICON_FILE = Path(tempfile.gettempdir()) / "damian_chat_admin_icon.ico"

DEFAULT_USER_PORT = 30021
DEFAULT_ADMIN_PORT = 30022
MAX_LOG_BYTES = 5 * 1024 * 1024  # 5MB，超过则轮转

IS_WINDOWS = os.name == "nt"
CREATE_NO_WINDOW = getattr(subprocess, "CREATE_NO_WINDOW", 0)
CREATE_NEW_PROCESS_GROUP = getattr(subprocess, "CREATE_NEW_PROCESS_GROUP", 0)

PROCESS_TERMINATE = 0x0001
PROCESS_QUERY_LIMITED_INFORMATION = 0x1000

# Win32 API 绑定（纯 ctypes，仅 Windows；失败时托盘功能自动降级）

WIN32_OK = False
if IS_WINDOWS:
    try:
        from ctypes import wintypes

        LRESULT = ctypes.c_ssize_t
        WNDPROC = ctypes.WINFUNCTYPE(
            LRESULT, ctypes.c_void_p, ctypes.c_uint, ctypes.c_size_t, ctypes.c_ssize_t
        )

        class GUID(ctypes.Structure):
            _fields_ = [
                ("Data1", ctypes.c_uint32),
                ("Data2", ctypes.c_uint16),
                ("Data3", ctypes.c_uint16),
                ("Data4", ctypes.c_ubyte * 8),
            ]

        class NOTIFYICONDATAW(ctypes.Structure):
            _fields_ = [
                ("cbSize", wintypes.DWORD),
                ("hWnd", ctypes.c_void_p),
                ("uID", wintypes.UINT),
                ("uFlags", wintypes.UINT),
                ("uCallbackMessage", wintypes.UINT),
                ("hIcon", ctypes.c_void_p),
                ("szTip", wintypes.WCHAR * 128),
                ("dwState", wintypes.DWORD),
                ("dwStateMask", wintypes.DWORD),
                ("szInfo", wintypes.WCHAR * 256),
                ("uTimeout", wintypes.UINT),
                ("szInfoTitle", wintypes.WCHAR * 64),
                ("dwInfoFlags", wintypes.DWORD),
                ("guidItem", GUID),
                ("hBalloonIcon", ctypes.c_void_p),
            ]

        class WNDCLASSEXW(ctypes.Structure):
            _fields_ = [
                ("cbSize", wintypes.UINT),
                ("style", wintypes.UINT),
                ("lpfnWndProc", WNDPROC),
                ("cbClsExtra", ctypes.c_int),
                ("cbWndExtra", ctypes.c_int),
                ("hInstance", ctypes.c_void_p),
                ("hIcon", ctypes.c_void_p),
                ("hCursor", ctypes.c_void_p),
                ("hbrBackground", ctypes.c_void_p),
                ("lpszMenuName", wintypes.LPCWSTR),
                ("lpszClassName", wintypes.LPCWSTR),
                ("hIconSm", ctypes.c_void_p),
            ]

        user32 = ctypes.WinDLL("user32", use_last_error=True)
        shell32 = ctypes.WinDLL("shell32", use_last_error=True)
        kernel32 = ctypes.WinDLL("kernel32", use_last_error=True)

        user32.DefWindowProcW.argtypes = [
            ctypes.c_void_p, ctypes.c_uint, ctypes.c_size_t, ctypes.c_ssize_t
        ]
        user32.DefWindowProcW.restype = LRESULT
        user32.RegisterClassExW.argtypes = [ctypes.POINTER(WNDCLASSEXW)]
        user32.RegisterClassExW.restype = ctypes.c_ushort
        user32.CreateWindowExW.argtypes = [
            ctypes.c_uint, ctypes.c_wchar_p, ctypes.c_wchar_p, ctypes.c_uint,
            ctypes.c_int, ctypes.c_int, ctypes.c_int, ctypes.c_int,
            ctypes.c_void_p, ctypes.c_void_p, ctypes.c_void_p, ctypes.c_void_p,
        ]
        user32.CreateWindowExW.restype = ctypes.c_void_p
        user32.GetMessageW.argtypes = [
            ctypes.POINTER(wintypes.MSG), ctypes.c_void_p, ctypes.c_uint, ctypes.c_uint
        ]
        user32.GetMessageW.restype = ctypes.c_int
        user32.TranslateMessage.argtypes = [ctypes.POINTER(wintypes.MSG)]
        user32.TranslateMessage.restype = wintypes.BOOL
        user32.DispatchMessageW.argtypes = [ctypes.POINTER(wintypes.MSG)]
        user32.DispatchMessageW.restype = LRESULT
        user32.PostMessageW.argtypes = [
            ctypes.c_void_p, ctypes.c_uint, ctypes.c_size_t, ctypes.c_ssize_t
        ]
        user32.PostMessageW.restype = wintypes.BOOL
        user32.PostQuitMessage.argtypes = [ctypes.c_int]
        user32.PostQuitMessage.restype = None
        user32.DestroyWindow.argtypes = [ctypes.c_void_p]
        user32.DestroyWindow.restype = wintypes.BOOL
        user32.RegisterWindowMessageW.argtypes = [ctypes.c_wchar_p]
        user32.RegisterWindowMessageW.restype = ctypes.c_uint
        user32.LoadImageW.argtypes = [
            ctypes.c_void_p, ctypes.c_wchar_p, ctypes.c_uint,
            ctypes.c_int, ctypes.c_int, ctypes.c_uint,
        ]
        user32.LoadImageW.restype = ctypes.c_void_p
        user32.LoadIconW.argtypes = [ctypes.c_void_p, ctypes.c_void_p]
        user32.LoadIconW.restype = ctypes.c_void_p
        user32.CreatePopupMenu.argtypes = []
        user32.CreatePopupMenu.restype = ctypes.c_void_p
        user32.AppendMenuW.argtypes = [
            ctypes.c_void_p, ctypes.c_uint, ctypes.c_size_t, ctypes.c_wchar_p
        ]
        user32.AppendMenuW.restype = wintypes.BOOL
        user32.TrackPopupMenu.argtypes = [
            ctypes.c_void_p, ctypes.c_uint, ctypes.c_int, ctypes.c_int,
            ctypes.c_int, ctypes.c_void_p, ctypes.c_void_p,
        ]
        user32.TrackPopupMenu.restype = ctypes.c_int
        user32.DestroyMenu.argtypes = [ctypes.c_void_p]
        user32.DestroyMenu.restype = wintypes.BOOL
        user32.SetForegroundWindow.argtypes = [ctypes.c_void_p]
        user32.SetForegroundWindow.restype = wintypes.BOOL
        user32.GetCursorPos.argtypes = [ctypes.POINTER(wintypes.POINT)]
        user32.GetCursorPos.restype = wintypes.BOOL

        shell32.Shell_NotifyIconW.argtypes = [ctypes.c_uint, ctypes.POINTER(NOTIFYICONDATAW)]
        shell32.Shell_NotifyIconW.restype = wintypes.BOOL

        kernel32.GetModuleHandleW.argtypes = [ctypes.c_wchar_p]
        kernel32.GetModuleHandleW.restype = ctypes.c_void_p
        kernel32.CreateMutexW.argtypes = [ctypes.c_void_p, wintypes.BOOL, ctypes.c_wchar_p]
        kernel32.CreateMutexW.restype = ctypes.c_void_p
        kernel32.CloseHandle.argtypes = [ctypes.c_void_p]
        kernel32.CloseHandle.restype = wintypes.BOOL
        kernel32.OpenProcess.argtypes = [wintypes.DWORD, wintypes.BOOL, wintypes.DWORD]
        kernel32.OpenProcess.restype = ctypes.c_void_p
        kernel32.QueryFullProcessImageNameW.argtypes = [
            ctypes.c_void_p, wintypes.DWORD, ctypes.c_void_p, ctypes.POINTER(wintypes.DWORD)
        ]
        kernel32.QueryFullProcessImageNameW.restype = wintypes.BOOL
        kernel32.TerminateProcess.argtypes = [ctypes.c_void_p, ctypes.c_uint]
        kernel32.TerminateProcess.restype = wintypes.BOOL
        kernel32.GetExitCodeProcess.argtypes = [ctypes.c_void_p, ctypes.POINTER(wintypes.DWORD)]
        kernel32.GetExitCodeProcess.restype = wintypes.BOOL

        WIN32_OK = True
    except Exception:
        WIN32_OK = False

def _clip(text, limit):
    text = str(text or "")
    return text[:limit]

def _append_gui_error(message):
    """GUI 自身异常记录到 logs/gui_error.log，便于排障（不弹日志框）。"""
    try:
        LOG_DIR.mkdir(parents=True, exist_ok=True)
        line = "[%s] %s\n" % (time.strftime("%Y-%m-%d %H:%M:%S"), message)
        with open(GUI_ERROR_LOG, "a", encoding="utf-8", errors="replace") as f:
            f.write(line)
    except Exception:
        pass

def _valid_port(value):
    return isinstance(value, int) and not isinstance(value, bool) and 1 <= value <= 65535

def load_config():
    """读取端口配置；文件缺失或损坏时回退默认端口。"""
    cfg = {"userPort": DEFAULT_USER_PORT, "adminPort": DEFAULT_ADMIN_PORT}
    try:
        if CONFIG_FILE.exists():
            data = json.loads(CONFIG_FILE.read_text(encoding="utf-8"))
            if isinstance(data, dict):
                u = data.get("userPort")
                a = data.get("adminPort")
                if _valid_port(u) and _valid_port(a) and u != a:
                    cfg = {"userPort": u, "adminPort": a}
    except Exception:
        pass
    return cfg

# 托盘图标（纯 ctypes Win32 Shell_NotifyIconW）

def _build_icon_bytes():
    """用纯 Python 生成 32x32 的托盘/窗口图标（绿色圆角方块 + 白色聊天气泡），ICO 格式。"""
    size = 32

    def clamp01(v):
        return 0.0 if v < 0.0 else (1.0 if v > 1.0 else v)

    def rounded_box_cov(x, y, x0, y0, x1, y1, r):
        cx = x + 0.5
        cy = y + 0.5
        hx = (x1 - x0) / 2.0
        hy = (y1 - y0) / 2.0
        mx = (x0 + x1) / 2.0
        my = (y0 + y1) / 2.0
        qx = abs(cx - mx) - (hx - r)
        qy = abs(cy - my) - (hy - r)
        ax = qx if qx > 0 else 0.0
        ay = qy if qy > 0 else 0.0
        dist = math.hypot(ax, ay) + min(max(qx, qy), 0.0) - r
        return clamp01(0.5 - dist)

    def in_tail(x, y):
        cx = x + 0.5
        cy = y + 0.5
        if cy < 19.5 or cy > 26.5 or cx < 9.5:
            return False
        return cx + cy <= 36.0

    rows = []
    for y in range(size):
        row = []
        for x in range(size):
            bg_cov = rounded_box_cov(x, y, 1.0, 1.0, 31.0, 31.0, 7.5)
            t = (y + 0.5) / size
            r = int(round(18 + (7 - 18) * t))
            g = int(round(208 + (168 - 208) * t))
            b = int(round(122 + (88 - 122) * t))
            a = bg_cov
            if bg_cov > 0.0:
                bc = rounded_box_cov(x, y, 6.5, 7.5, 25.5, 20.5, 4.5)
                if in_tail(x, y):
                    bc = max(bc, 1.0)
                if bc > 0.0:
                    r = int(r * (1 - bc) + 255 * bc)
                    g = int(g * (1 - bc) + 255 * bc)
                    b = int(b * (1 - bc) + 255 * bc)
                    a = max(a, bc)
                    for dx in (11.0, 16.0, 21.0):
                        d = math.hypot(x + 0.5 - dx, y + 0.5 - 14.0)
                        dc = clamp01(1.9 - d + 0.5)
                        if dc > 0.0:
                            r = int(r * (1 - dc) + 18 * dc)
                            g = int(g * (1 - dc) + 190 * dc)
                            b = int(b * (1 - dc) + 100 * dc)
            row.append((
                max(0, min(255, r)),
                max(0, min(255, g)),
                max(0, min(255, b)),
                int(round(max(0.0, min(1.0, a)) * 255)),
            ))
        rows.append(row)

    xor = bytearray()
    for y in range(size - 1, -1, -1):
        for x in range(size):
            r, g, b, a = rows[y][x]
            xor += bytes((b, g, r, a))
    and_mask = bytes(((size + 7) // 8) * size)
    bih = struct.pack(
        "<IiiHHIIiiII", 40, size, size * 2, 1, 32, 0,
        len(xor) + len(and_mask), 0, 0, 0, 0
    )
    image = bih + bytes(xor) + and_mask
    header = struct.pack("<HHH", 0, 1, 1)
    entry = struct.pack("<BBBBHHII", size, size, 0, 0, 1, 32, len(image), 22)
    return header + entry + image

def _ensure_icon_file():
    """生成图标文件并返回路径；失败返回 None。"""
    try:
        ICON_FILE.write_bytes(_build_icon_bytes())
        return str(ICON_FILE)
    except Exception:
        return None

if WIN32_OK:
    class TrayIcon(threading.Thread):
        """Windows 系统托盘图标：独立线程创建隐藏窗口并运行消息循环。

        所有动作都通过回调投递到主线程队列（由 Tk 轮询），不直接操作 tkinter。
        """

        WM_TRAY = 0x8000 + 1
        TRAY_ID = 1
        ID_RESTORE = 40001
        ID_START = 40002
        ID_STOP = 40003
        ID_OPEN_USER = 40004
        ID_OPEN_ADMIN = 40005
        ID_EXIT = 40006

        def __init__(self, ico_path, tooltip, is_running, on_action, on_status):
            super().__init__(daemon=True, name="chat-admin-tray")
            self._ico_path = ico_path or ""
            self._tooltip = _clip(tooltip, 127)
            self._is_running = is_running
            self._on_action = on_action
            self._on_status = on_status
            self._hwnd = None
            self._hicon = None
            self._wndproc = None
            self._icon_added = False
            self._wm_taskbar_created = 0
            self._ready_sent = False

        def _load_icon(self):
            if self._ico_path:
                try:
                    h = user32.LoadImageW(None, self._ico_path, 1, 32, 32, 0x10)
                    if h:
                        return h
                except Exception:
                    pass
            try:
                return user32.LoadIconW(None, 32512)  # IDI_APPLICATION 兜底
            except Exception:
                return None

        def _make_nid(self, hwnd):
            nid = NOTIFYICONDATAW()
            nid.cbSize = ctypes.sizeof(NOTIFYICONDATAW)
            nid.hWnd = hwnd
            nid.uID = self.TRAY_ID
            nid.uFlags = 0x1 | 0x2 | 0x4  # NIF_MESSAGE | NIF_ICON | NIF_TIP
            nid.uCallbackMessage = self.WM_TRAY
            nid.hIcon = self._hicon or 0
            nid.szTip = self._tooltip
            return nid

        def _add_icon(self, hwnd):
            try:
                nid = self._make_nid(hwnd)
            except Exception:
                return False
            for _ in range(6):
                try:
                    if shell32.Shell_NotifyIconW(0, ctypes.byref(nid)):  # NIM_ADD
                        self._icon_added = True
                        return True
                except Exception:
                    pass
                time.sleep(0.2)
            return False

        def _remove_icon(self, hwnd):
            try:
                nid = NOTIFYICONDATAW()
                nid.cbSize = ctypes.sizeof(NOTIFYICONDATAW)
                nid.hWnd = hwnd
                nid.uID = self.TRAY_ID
                shell32.Shell_NotifyIconW(2, ctypes.byref(nid))  # NIM_DELETE
            except Exception:
                pass

        # 对外方法（主线程调用）

        def set_tooltip(self, text):
            self._tooltip = _clip(text, 127)
            hwnd = self._hwnd
            if not hwnd:
                return
            try:
                nid = self._make_nid(hwnd)
                nid.uFlags = 0x4  # NIF_TIP
                shell32.Shell_NotifyIconW(1, ctypes.byref(nid))  # NIM_MODIFY
            except Exception:
                pass

        def notify(self, title, text):
            hwnd = self._hwnd
            if not hwnd:
                return
            try:
                nid = NOTIFYICONDATAW()
                nid.cbSize = ctypes.sizeof(NOTIFYICONDATAW)
                nid.hWnd = hwnd
                nid.uID = self.TRAY_ID
                nid.uFlags = 0x10  # NIF_INFO
                nid.szInfoTitle = _clip(title, 63)
                nid.szInfo = _clip(text, 255)
                nid.uTimeout = 5000
                nid.dwInfoFlags = 0x1  # NIIF_INFO
                shell32.Shell_NotifyIconW(1, ctypes.byref(nid))  # NIM_MODIFY
            except Exception:
                pass

        def stop(self):
            hwnd = self._hwnd
            if hwnd:
                try:
                    user32.PostMessageW(hwnd, 0x0010, 0, 0)  # WM_CLOSE
                except Exception:
                    pass
            if self.is_alive():
                try:
                    self.join(timeout=1.5)
                except Exception:
                    pass

        def _wnd_proc(self, hwnd, msg, wparam, lparam):
            hwnd_i = int(hwnd) if hwnd else 0
            try:
                if self._wm_taskbar_created and msg == self._wm_taskbar_created:
                    # 资源管理器重启后重新注册托盘图标
                    self._icon_added = False
                    self._add_icon(hwnd_i)
                    return 0
                if msg == self.WM_TRAY:
                    event = int(lparam) & 0xFFFF
                    if event in (0x0202, 0x0203):  # WM_LBUTTONUP / WM_LBUTTONDBLCLK
                        self._on_action("restore")
                    elif event == 0x0205:  # WM_RBUTTONUP
                        self._show_menu(hwnd_i)
                    return 0
                if msg == 0x0010:  # WM_CLOSE
                    try:
                        user32.DestroyWindow(hwnd_i)
                    except Exception:
                        pass
                    return 0
                if msg == 0x0002:  # WM_DESTROY
                    self._remove_icon(hwnd_i)
                    self._icon_added = False
                    try:
                        user32.PostQuitMessage(0)
                    except Exception:
                        pass
                    return 0
            except Exception:
                pass
            try:
                return user32.DefWindowProcW(hwnd_i, msg, wparam, lparam)
            except Exception:
                return 0

        def _show_menu(self, hwnd):
            hmenu = None
            try:
                hmenu = user32.CreatePopupMenu()
                if not hmenu:
                    return
                try:
                    running = bool(self._is_running())
                except Exception:
                    running = False
                mf_string = 0x0
                mf_grayed = 0x1
                mf_separator = 0x800
                user32.AppendMenuW(hmenu, mf_string, self.ID_RESTORE, "打开管理面板")
                user32.AppendMenuW(hmenu, mf_separator, 0, None)
                user32.AppendMenuW(
                    hmenu, mf_string | (mf_grayed if running else 0),
                    self.ID_START, "启动服务"
                )
                user32.AppendMenuW(
                    hmenu, mf_string | (0 if running else mf_grayed),
                    self.ID_STOP, "停止服务"
                )
                user32.AppendMenuW(hmenu, mf_separator, 0, None)
                user32.AppendMenuW(hmenu, mf_string, self.ID_OPEN_USER, "打开用户站")
                user32.AppendMenuW(hmenu, mf_string, self.ID_OPEN_ADMIN, "打开 Web 后台")
                user32.AppendMenuW(hmenu, mf_separator, 0, None)
                user32.AppendMenuW(hmenu, mf_string, self.ID_EXIT, "退出管理面板")

                pt = wintypes.POINT()
                user32.GetCursorPos(ctypes.byref(pt))
                user32.SetForegroundWindow(hwnd)
                cmd = user32.TrackPopupMenu(
                    hmenu, 0x0002 | 0x0100,  # TPM_RIGHTBUTTON | TPM_RETURNCMD
                    pt.x, pt.y, 0, hwnd, None
                )
                user32.PostMessageW(hwnd, 0x0000, 0, 0)  # WM_NULL，菜单关闭后的已知修正
                action = {
                    self.ID_RESTORE: "restore",
                    self.ID_START: "start",
                    self.ID_STOP: "stop",
                    self.ID_OPEN_USER: "open_user",
                    self.ID_OPEN_ADMIN: "open_admin",
                    self.ID_EXIT: "exit",
                }.get(int(cmd or 0))
                if action:
                    self._on_action(action)
            except Exception:
                pass
            finally:
                if hmenu:
                    try:
                        user32.DestroyMenu(hmenu)
                    except Exception:
                        pass

        def run(self):
            try:
                hinst = kernel32.GetModuleHandleW(None)
                self._wndproc = WNDPROC(self._wnd_proc)
                cls_name = "DamianChatTrayWnd_%d_%d" % (os.getpid(), id(self) & 0xFFFF)
                wc = WNDCLASSEXW()
                wc.cbSize = ctypes.sizeof(WNDCLASSEXW)
                wc.style = 0
                wc.lpfnWndProc = self._wndproc
                wc.cbClsExtra = 0
                wc.cbWndExtra = 0
                wc.hInstance = hinst
                wc.hIcon = 0
                wc.hCursor = 0
                wc.hbrBackground = 0
                wc.lpszMenuName = None
                wc.lpszClassName = cls_name
                wc.hIconSm = 0
                if not user32.RegisterClassExW(ctypes.byref(wc)):
                    raise OSError("RegisterClassExW 失败（%d）" % ctypes.get_last_error())
                self._wm_taskbar_created = user32.RegisterWindowMessageW("TaskbarCreated")
                hwnd = user32.CreateWindowExW(
                    0, cls_name, "DamianChatTray", 0,
                    0, 0, 0, 0, None, None, hinst, None
                )
                if not hwnd:
                    raise OSError("CreateWindowExW 失败（%d）" % ctypes.get_last_error())
                self._hwnd = hwnd
                self._hicon = self._load_icon()
                if not self._add_icon(hwnd):
                    try:
                        user32.DestroyWindow(hwnd)
                    except Exception:
                        pass
                    self._hwnd = None
                    raise OSError("Shell_NotifyIcon 注册失败")
                self._ready_sent = True
                try:
                    self._on_status("ready", "")
                except Exception:
                    pass
                msg = wintypes.MSG()
                while True:
                    ret = user32.GetMessageW(ctypes.byref(msg), None, 0, 0)
                    if ret <= 0:
                        break
                    user32.TranslateMessage(ctypes.byref(msg))
                    user32.DispatchMessageW(ctypes.byref(msg))
            except Exception as exc:
                if not self._ready_sent:
                    try:
                        self._on_status("failed", str(exc))
                    except Exception:
                        pass
            finally:
                self._hwnd = None
                self._icon_added = False

# 系统探测 / 进程工具（可在任意线程调用）

# 本机回环请求专用 opener：显式禁用一切代理（环境变量 / Windows 系统代理），避免代理软件把 127.0.0.1 的健康检查或停服令牌请求转发到本机之外。
_LOCAL_OPENER = urllib.request.build_opener(urllib.request.ProxyHandler({}))

def _health_ok(port, timeout=2.0):
    """用户站健康检查：GET /health -> 200。"""
    try:
        url = "http://127.0.0.1:%d/health" % int(port)
        with _LOCAL_OPENER.open(url, timeout=timeout) as resp:
            return resp.status == 200
    except Exception:
        return False

def _admin_alive(port, timeout=1.5):
    """管理后台端口存活探测：只要返回任意 HTTP 响应即视为存活（包含 401/403）。"""
    try:
        url = "http://127.0.0.1:%d/api/admin/auth/bootstrap" % int(port)
        req = urllib.request.Request(url, headers={"Accept": "application/json"})
        with _LOCAL_OPENER.open(req, timeout=timeout) as resp:
            return 100 <= resp.status < 600
    except urllib.error.HTTPError as exc:
        try:
            return 100 <= int(exc.code) < 600
        except Exception:
            return False
    except Exception:
        return False

def _lan_ipv4_addresses():
    """返回本机可供局域网/手机访问的 IPv4 地址（按可用性排序，过滤回环与链路本地地址）。

    只读取本机路由表/网卡地址，不发送任何真实网络包；用于在界面提示手机访问地址。
    """
    ips = []

    def add(ip):
        ip = str(ip or "").strip()
        if not ip or ip.startswith("127.") or ip.startswith("169.254.") or ip == "0.0.0.0":
            return
        if ip not in ips:
            ips.append(ip)

    try:
        s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
        try:
            # UDP connect 不发包，仅让系统按路由表选出默认出口网卡地址。
            s.connect(("192.0.2.1", 9))
            add(s.getsockname()[0])
        except Exception:
            pass
        finally:
            try:
                s.close()
            except Exception:
                pass
    except Exception:
        pass
    try:
        for info in socket.getaddrinfo(socket.gethostname(), None, socket.AF_INET):
            add(info[4][0])
    except Exception:
        pass
    return ips

def _request_shutdown(admin_port, token, timeout=2.5):
    """请求 Go 后端优雅停止：POST http://127.0.0.1:<adminPort>/__gui/shutdown + 令牌头。

    返回值：
      True  —— 服务端明确返回 200；
      False —— 请求未发送 / 被拒（401、403 等）；
      None  —— 请求已送达但回包前连接被关闭（服务端可能已开始优雅退出），
               调用方应先等待进程自行退出，超时后再强杀。
    """
    if not admin_port or not token:
        return False
    try:
        req = urllib.request.Request(
            "http://127.0.0.1:%d/__gui/shutdown" % int(admin_port),
            data=b"",
            method="POST",
            headers={
                "X-Shutdown-Token": str(token),
                "Accept": "application/json",
            },
        )
        with _LOCAL_OPENER.open(req, timeout=timeout) as resp:
            return resp.status == 200
    except urllib.error.HTTPError:
        return False
    except Exception as exc:
        reason = getattr(exc, "reason", None)
        peer_closed_types = (ConnectionResetError, ConnectionAbortedError, http.client.RemoteDisconnected)
        if isinstance(exc, peer_closed_types) or isinstance(reason, peer_closed_types):
            return None
        text = str(exc).lower()
        if "remote end closed" in text or "connection reset" in text or "connection aborted" in text:
            return None
        return False

def _read_persisted_shutdown_token():
    """读取后端写入 Data/shutdown.token 的停服令牌（用于优雅停止外部实例）。"""
    for name in ("Data", "data"):
        p = BASE_DIR / name / "shutdown.token"
        try:
            if p.exists():
                tok = p.read_text(encoding="utf-8", errors="ignore").strip()
                if len(tok) >= 16:
                    return tok
        except Exception:
            pass
    return ""

def _try_graceful_shutdown(admin_port, local_token, timeout=2.5):
    """依次尝试本地令牌与 Data/shutdown.token 文件令牌请求后端优雅停止。"""
    if not admin_port:
        return False
    tried = []
    for tok in (local_token, _read_persisted_shutdown_token()):
        if not tok or tok in tried:
            continue
        tried.append(tok)
        res = _request_shutdown(int(admin_port), tok, timeout=timeout)
        if res is True or res is None:
            return res
    return False

def _pid_alive(pid):
    try:
        pid = int(pid)
    except Exception:
        return False
    if IS_WINDOWS and WIN32_OK:
        handle = None
        try:
            handle = kernel32.OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION, False, pid)
            if not handle:
                return False
            code = wintypes.DWORD(0)
            if not kernel32.GetExitCodeProcess(handle, ctypes.byref(code)):
                return False
            return code.value == 259  # STILL_ACTIVE
        except Exception:
            return False
        finally:
            if handle:
                try:
                    kernel32.CloseHandle(handle)
                except Exception:
                    pass
    return _proc_info(pid) is not None

def _wait_pid_gone(pid, timeout=8.0):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if not _pid_alive(pid):
            return True
        time.sleep(0.15)
    return not _pid_alive(pid)

def _clean_child_env():
    """子进程干净环境：剔除宿主可能继承的 WX_* 与 JWT_SECRET 覆盖项。

    避免外部环境变量把后端切到开发目录、放开额外跨源来源、覆盖密钥或关闭校验，
    保证 GUI 拉起/配置的一定是按 server 目录默认生产配置运行。
    """
    env = {}
    for k, v in os.environ.items():
        ku = k.upper()
        if ku.startswith("WX_") or ku == "JWT_SECRET":
            continue
        env[k] = v
    return env

# 与 Go 端 validAdminUsername / ValidatePassword 规则保持一致的本地预校验（最终以后端校验为准）
_ADMIN_USERNAME_RE = re.compile(r"^[A-Za-z][A-Za-z0-9_.-]{2,31}$")
_WEAK_ADMIN_PASSWORDS = {
    "12345678", "123456789", "1234567890", "11111111", "00000000",
    "password", "password1", "passw0rd", "admin123", "administrator",
    "qwerty123", "abc12345", "a1234567", "asd12345", "1234567a",
    "88888888", "66666666", "00000001", "test1234", "user1234",
}

def _valid_admin_username(username):
    return bool(_ADMIN_USERNAME_RE.match(username or ""))

def _validate_admin_password(password):
    """返回空字符串表示通过，否则返回中文错误提示。"""
    if not password:
        return "请输入密码"
    if len(password) < 8:
        return "密码至少 8 位"
    if len(password) > 32:
        return "密码最多 32 位"
    has_letter = any(("a" <= c <= "z") or ("A" <= c <= "Z") for c in password)
    has_digit = any("0" <= c <= "9" for c in password)
    has_other = any(not (("a" <= c <= "z") or ("A" <= c <= "Z") or ("0" <= c <= "9")) for c in password)
    if (int(has_letter) + int(has_digit) + int(has_other)) < 2:
        return "密码需包含字母与数字两类字符"
    if password.lower() in _WEAK_ADMIN_PASSWORDS:
        return "该密码过于简单，请换一个"
    if len(set(password)) <= 2:
        return "密码不能是重复字符"
    return ""

def _read_superadmin_info():
    """读取当前超级管理员用户名（仅用户名，不涉及任何密码/哈希）。

    返回 (ok, username_or_None, error_text)。
    """
    if not ADMIN_ACCOUNTS_FILE.exists():
        return True, None, ""
    try:
        data = json.loads(ADMIN_ACCOUNTS_FILE.read_text(encoding="utf-8"))
    except Exception:
        return False, None, "管理员账号文件损坏或无法读取"
    accounts = data.get("Accounts") if isinstance(data, dict) else None
    if not isinstance(accounts, list):
        return True, None, ""
    for acc in accounts:
        if isinstance(acc, dict) and acc.get("Role") == "owner":
            name = str(acc.get("Username") or "").strip()
            if name:
                return True, name, ""
    return True, None, ""

def _run_gui_set_superadmin(username, password, nickname=""):
    """调用 wechatweb.exe gui-set-superadmin 写入超级管理员账号。

    密码只经子进程 stdin 传入（不走命令行参数/环境变量，不落日志），
    由 Go 端复用与后台一致的校验与 Argon2id 加盐哈希后原子写入账号文件。
    返回 (ok, error_message, action)。
    """
    if not EXE_FILE.exists():
        return False, "未找到 wechatweb.exe，请确认 wechatweb.exe 位于本程序同一目录", ""
    payload = json.dumps(
        {"username": username, "password": password, "nickname": nickname or ""},
        ensure_ascii=False,
    ).encode("utf-8")
    try:
        cp = subprocess.run(
            [str(EXE_FILE), "gui-set-superadmin"],
            cwd=str(BASE_DIR),
            env=_clean_child_env(),
            input=payload,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            timeout=20,
            creationflags=CREATE_NO_WINDOW,
        )
    except subprocess.TimeoutExpired:
        return False, "写入管理员账号超时，请重试", ""
    except Exception as exc:
        return False, "调用后端写入管理员账号失败：%s" % exc, ""
    out = (cp.stdout or b"").decode("utf-8", errors="replace").strip()
    res = None
    if out:
        try:
            res = json.loads(out.splitlines()[-1])
        except Exception:
            res = None
    if isinstance(res, dict) and res.get("ok") is True:
        return True, "", str(res.get("action") or "")
    err = ""
    if isinstance(res, dict):
        err = str(res.get("error") or "")
    if not err:
        err = "写入管理员账号失败（退出码 %s）" % cp.returncode
    return False, err, ""

def _port_open(port, host="127.0.0.1", timeout=0.3):
    """TCP 探测端口是否在监听（能建立连接即视为占用）。"""
    sock = None
    try:
        sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
        sock.settimeout(timeout)
        return sock.connect_ex((host, int(port))) == 0
    except Exception:
        return False
    finally:
        if sock is not None:
            try:
                sock.close()
            except Exception:
                pass

def _listening_pids(port):
    """用 netstat 解析指定端口 LISTENING 的 PID（标准库 + 系统命令）。"""
    pids = set()
    try:
        out = subprocess.run(
            ["netstat", "-ano", "-p", "tcp"],
            capture_output=True, text=True, errors="replace",
            timeout=6, creationflags=CREATE_NO_WINDOW,
        )
        suffix = ":%d" % int(port)
        for line in out.stdout.splitlines():
            if "LISTENING" not in line:
                continue
            parts = line.split()
            if len(parts) >= 5 and parts[1].endswith(suffix) and parts[-1].isdigit():
                pids.add(int(parts[-1]))
    except Exception:
        pass
    return pids

def _first_listening_pid(port):
    pids = _listening_pids(port)
    return min(pids) if pids else None

def _proc_info(pid):
    """返回 (进程名, 可执行路径)；查询不到返回 None。"""
    try:
        pid = int(pid)
    except Exception:
        return None
    if IS_WINDOWS and WIN32_OK:
        handle = None
        try:
            handle = kernel32.OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION, False, pid)
            if handle:
                buf = ctypes.create_unicode_buffer(32768)
                size = wintypes.DWORD(len(buf))
                ok_query = kernel32.QueryFullProcessImageNameW(
                    handle, 0, ctypes.cast(buf, ctypes.c_void_p), ctypes.byref(size)
                )
                if ok_query and buf.value:
                    path = buf.value
                    return os.path.basename(path), path
        except Exception:
            pass
        finally:
            if handle:
                try:
                    kernel32.CloseHandle(handle)
                except Exception:
                    pass
    try:
        script = (
            "$p=Get-CimInstance Win32_Process -Filter 'ProcessId=%d';"
            "if($p){$p.Name; $p.ExecutablePath}" % pid
        )
        out = subprocess.run(
            ["powershell", "-NoProfile", "-Command", script],
            capture_output=True, text=True, errors="replace",
            timeout=5, creationflags=CREATE_NO_WINDOW,
        )
        lines = [x.strip() for x in out.stdout.splitlines() if x.strip()]
        if not lines:
            return None
        name = lines[0]
        path = lines[1] if len(lines) > 1 else ""
        return name, path
    except Exception:
        return None

def _path_under(path, base):
    if not path:
        return False
    try:
        p = os.path.normcase(os.path.abspath(path))
        b = os.path.normcase(os.path.abspath(str(base)))
        return p == b or p.startswith(b + os.sep)
    except Exception:
        return False

def _is_project_wechatweb(pid):
    """仅当进程名为 wechatweb.exe 且位于本项目 server 目录下才返回 True。"""
    info = _proc_info(pid)
    if not info:
        return False
    name, path = info
    return name.lower() == "wechatweb.exe" and _path_under(path, BASE_DIR)

def _pid_start_ms(pid):
    """进程启动时间（Unix 毫秒）；查询失败返回 None。"""
    try:
        script = (
            "$p=Get-CimInstance Win32_Process -Filter 'ProcessId={pid}';"
            "if($p){{[DateTimeOffset]$p.CreationDate | ForEach-Object "
            "{{ $_.ToUnixTimeMilliseconds() }}}}"
        ).format(pid=int(pid))
        out = subprocess.run(
            ["powershell", "-NoProfile", "-Command", script],
            capture_output=True, text=True, errors="replace",
            timeout=5, creationflags=CREATE_NO_WINDOW,
        )
        text = out.stdout.strip()
        if not text:
            return None
        return int(float(text.splitlines()[-1].strip()))
    except Exception:
        return None

def _binary_newer_than_pid(pid):
    """磁盘上的 wechatweb.exe 是否晚于该进程启动（说明进程跑的是旧程序）。"""
    try:
        exe_ms = EXE_FILE.stat().st_mtime * 1000.0
        start_ms = _pid_start_ms(pid)
        if start_ms is None:
            return False
        return exe_ms > start_ms + 1000.0
    except Exception:
        return False

def _force_kill_pid(pid):
    """强制结束指定 PID：优先 taskkill /F /T，失败则 TerminateProcess 兜底。"""
    try:
        res = subprocess.run(
            ["taskkill", "/F", "/T", "/PID", str(int(pid))],
            capture_output=True, timeout=8, creationflags=CREATE_NO_WINDOW,
        )
        if res.returncode == 0:
            return True
    except Exception:
        pass
    if IS_WINDOWS and WIN32_OK:
        handle = None
        try:
            handle = kernel32.OpenProcess(PROCESS_TERMINATE, False, int(pid))
            if handle:
                return bool(kernel32.TerminateProcess(handle, 1))
        except Exception:
            return False
        finally:
            if handle:
                try:
                    kernel32.CloseHandle(handle)
                except Exception:
                    pass
    return False

def _wait_proc(proc, timeout):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        try:
            if proc.poll() is not None:
                return True
        except Exception:
            return True
        time.sleep(0.1)
    try:
        return proc.poll() is not None
    except Exception:
        return True

def _wait_port_closed(port, timeout=3.0):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if not _port_open(port, timeout=0.25):
            return True
        time.sleep(0.15)
    return not _port_open(port, timeout=0.25)

def _read_log_last_line():
    """读取 console.log 最后一行非空内容（仅用于启动失败时的错误提示）。"""
    try:
        if not LOG_FILE.exists():
            return ""
        size = LOG_FILE.stat().st_size
        with open(LOG_FILE, "rb") as f:
            if size > 8192:
                f.seek(size - 8192)
            data = f.read().decode("utf-8", errors="replace")
        lines = [ln.strip() for ln in data.splitlines() if ln.strip()]
        return lines[-1][:200] if lines else ""
    except Exception:
        return ""

def _exit_code_hint(rc):
    hints = {
        1: "（常见原因：端口被占用、数据/配置文件损坏或静态资源缺失）",
        2: "（常见原因：运行时错误）",
        0xC0000135: "（缺少依赖的运行库或 DLL）",
        0xC0000005: "（内存访问异常）",
    }
    try:
        return hints.get(int(rc) & 0xFFFFFFFF, "")
    except Exception:
        return ""

_SINGLE_MUTEX = None

def _acquire_single_instance():
    """命名互斥量保证只有一个管理面板实例在运行；非 Windows 或失败时放行。"""
    global _SINGLE_MUTEX
    if not (IS_WINDOWS and WIN32_OK):
        return True
    try:
        handle = kernel32.CreateMutexW(
            None, False, "Local\\DamianChatAdminGui_SingleInstance_v1"
        )
        if not handle:
            return True
        if ctypes.get_last_error() == 183:  # ERROR_ALREADY_EXISTS
            try:
                kernel32.CloseHandle(handle)
            except Exception:
                pass
            return False
        _SINGLE_MUTEX = handle
        return True
    except Exception:
        return True

_STATUS_COLORS = {
    "running": "#0b8043",
    "stopped": "#666666",
    "busy": "#b26a00",
    "error": "#c62828",
}

class AdminApp:
    """tkinter 管理面板：端口设置、服务启停、打开站点、托盘驻留。"""

    def __init__(self, root):
        self.root = root
        self.cfg = load_config()

        self.proc = None             # 本 GUI 拉起的子进程；外部实例为 None
        self.external = False        # 端口上是已接管的外部实例
        self.external_pid = None
        self.active_ports = None     # 当前运行实例实际使用的 (user, admin)
        self.desired_running = False # 期望服务处于运行状态（用于异常自动重启）
        self.busy = None             # None / "starting" / "stopping" / "restarting"
        self._auto_restart = False
        self._exit_pending_stop = False
        self._epoch = 0
        self.crash_restarts = []
        self.token = secrets.token_hex(24)

        # 日志句柄（静默写文件，不在界面展示）
        self.log_handle = None

        self.tray = None
        self.tray_available = False
        self._tray_error = ""
        self.hidden_hint_shown = False
        self._ui_running = False
        self._ui_queue = queue.Queue()
        self._alive = True
        self._external_check_inflight = False
        self._ico_path = None

        self.status_var = tk.StringVar(value="已停止")
        self.pid_var = tk.StringVar(value="-")
        self.tip_var = tk.StringVar(value="尚未启动")
        self.hint_var = tk.StringVar(
            value="关闭窗口后程序将最小化到系统托盘继续运行，服务不受影响；右键托盘图标可退出（退出时会同时停止服务）。"
        )
        self.admin_status_var = tk.StringVar(value="读取中…")
        self.admin_user_var = tk.StringVar(value="")
        self.admin_pwd_var = tk.StringVar(value="")
        self.admin_pwd2_var = tk.StringVar(value="")

        self._build_ui()
        try:
            self.root.report_callback_exception = self._on_tk_exception
        except Exception:
            pass

        self._init_tray()
        self._set_status("已停止", "stopped")
        self._refresh_superadmin_status()
        self._update_controls()

        self.root.protocol("WM_DELETE_WINDOW", self.on_close)
        self.root.after(100, self._drain_queue)
        self.root.after(1200, self._poll)
        # 窗口显示后自动拉起服务；端口已有本服务实例时自动接管状态
        self.root.after(300, self.start_service)

    def _build_ui(self):
        self.root.title("大面聊天 · 服务管理")
        self.root.resizable(False, False)

        try:
            import tkinter.font as tkfont
            base = tkfont.nametofont("TkDefaultFont")
            self._bold_font = base.copy()
            self._bold_font.configure(weight="bold", size=max(10, int(base.cget("size"))))
        except Exception:
            self._bold_font = None

        port_frame = ttk.LabelFrame(self.root, text="端口设置")
        port_frame.pack(fill="x", padx=12, pady=(12, 6))
        port_frame.columnconfigure(2, weight=1)

        ttk.Label(port_frame, text="用户站端口").grid(
            row=0, column=0, sticky="w", padx=(10, 6), pady=(8, 4)
        )
        self.user_entry = ttk.Entry(port_frame, width=8)
        self.user_entry.grid(row=0, column=1, sticky="w", padx=(0, 8), pady=(8, 4))
        ttk.Label(port_frame, text="网站访问端口（局域网可访问）", foreground="#666").grid(
            row=0, column=2, sticky="w", pady=(8, 4)
        )

        ttk.Label(port_frame, text="后台端口").grid(
            row=1, column=0, sticky="w", padx=(10, 6), pady=(4, 8)
        )
        self.admin_entry = ttk.Entry(port_frame, width=8)
        self.admin_entry.grid(row=1, column=1, sticky="w", padx=(0, 8), pady=(4, 8))
        ttk.Label(port_frame, text="仅本机 127.0.0.1 可访问", foreground="#666").grid(
            row=1, column=2, sticky="w", pady=(4, 8)
        )

        self.btn_save = ttk.Button(port_frame, text="保存并应用", command=self.save_config)
        self.btn_save.grid(row=0, column=3, rowspan=2, sticky="e", padx=(12, 10), pady=8)

        self.user_entry.insert(0, str(self.cfg["userPort"]))
        self.admin_entry.insert(0, str(self.cfg["adminPort"]))

        # 超级管理员账号（Web 后台登录）
        account_frame = ttk.LabelFrame(self.root, text="超级管理员账号（Web 后台登录）")
        account_frame.pack(fill="x", padx=12, pady=6)
        account_frame.columnconfigure(2, weight=1)

        ttk.Label(account_frame, text="当前状态").grid(
            row=0, column=0, sticky="w", padx=(10, 6), pady=(8, 2)
        )
        self.admin_status_label = tk.Label(
            account_frame, textvariable=self.admin_status_var, anchor="w", fg="#666666"
        )
        self.admin_status_label.grid(
            row=0, column=1, columnspan=3, sticky="w", padx=(0, 10), pady=(8, 2)
        )

        ttk.Label(account_frame, text="用户名").grid(
            row=1, column=0, sticky="w", padx=(10, 6), pady=4
        )
        self.admin_user_entry = ttk.Entry(
            account_frame, width=20, textvariable=self.admin_user_var
        )
        self.admin_user_entry.grid(row=1, column=1, sticky="w", pady=4)
        ttk.Label(account_frame, text="3-32 位，字母开头", foreground="#666").grid(
            row=1, column=2, sticky="w", padx=(8, 10), pady=4
        )

        ttk.Label(account_frame, text="密码").grid(
            row=2, column=0, sticky="w", padx=(10, 6), pady=4
        )
        self.admin_pwd_entry = ttk.Entry(
            account_frame, width=20, show="•", textvariable=self.admin_pwd_var
        )
        self.admin_pwd_entry.grid(row=2, column=1, sticky="w", pady=4)
        ttk.Label(account_frame, text="8-32 位，含字母与数字", foreground="#666").grid(
            row=2, column=2, sticky="w", padx=(8, 10), pady=4
        )

        ttk.Label(account_frame, text="确认密码").grid(
            row=3, column=0, sticky="w", padx=(10, 6), pady=(4, 8)
        )
        self.admin_pwd2_entry = ttk.Entry(
            account_frame, width=20, show="•", textvariable=self.admin_pwd2_var
        )
        self.admin_pwd2_entry.grid(row=3, column=1, sticky="w", pady=(4, 8))
        try:
            self.admin_pwd2_entry.bind("<Return>", lambda _e: self.configure_superadmin())
        except Exception:
            pass

        self.btn_admin_account = ttk.Button(
            account_frame, text="配置并生效", command=self.configure_superadmin
        )
        self.btn_admin_account.grid(
            row=1, column=3, rowspan=3, sticky="e", padx=(12, 10), pady=8
        )

        status_frame = ttk.LabelFrame(self.root, text="运行状态")
        status_frame.pack(fill="x", padx=12, pady=6)
        status_frame.columnconfigure(1, weight=1)

        ttk.Label(status_frame, text="状态").grid(
            row=0, column=0, sticky="w", padx=(10, 6), pady=(8, 2)
        )
        self.status_label = tk.Label(
            status_frame, textvariable=self.status_var, font=self._bold_font,
            fg="#666666", anchor="w"
        )
        self.status_label.grid(row=0, column=1, sticky="w", pady=(8, 2))
        ttk.Label(status_frame, text="PID").grid(
            row=0, column=2, sticky="e", padx=(6, 4), pady=(8, 2)
        )
        ttk.Label(status_frame, textvariable=self.pid_var, width=10).grid(
            row=0, column=3, sticky="w", padx=(0, 10), pady=(8, 2)
        )

        ttk.Label(status_frame, text="地址").grid(
            row=1, column=0, sticky="nw", padx=(10, 6), pady=(2, 8)
        )
        ttk.Label(
            status_frame, textvariable=self.tip_var, foreground="#444",
            wraplength=470, justify="left"
        ).grid(row=1, column=1, columnspan=3, sticky="w", padx=(0, 10), pady=(2, 8))

        btns = ttk.Frame(self.root)
        btns.pack(fill="x", padx=12, pady=6)
        self.btn_start = ttk.Button(btns, text="启动服务", command=self.start_service)
        self.btn_start.pack(side="left", padx=(0, 6))
        self.btn_stop = ttk.Button(btns, text="停止服务", command=self.stop_service)
        self.btn_stop.pack(side="left", padx=(0, 6))
        self.btn_restart = ttk.Button(btns, text="重启服务", command=self.restart_service)
        self.btn_restart.pack(side="left", padx=(0, 6))

        self.btn_admin = ttk.Button(btns, text="打开 Web 后台", command=self.open_admin_site)
        self.btn_admin.pack(side="right", padx=(6, 0))
        self.btn_user = ttk.Button(btns, text="打开用户站", command=self.open_user_site)
        self.btn_user.pack(side="right", padx=(6, 0))

        ttk.Label(
            self.root, textvariable=self.hint_var, foreground="#777",
            wraplength=560, justify="left"
        ).pack(fill="x", padx=14, pady=(2, 10))

        try:
            self.root.update_idletasks()
            w = max(600, self.root.winfo_reqwidth())
            h = max(300, self.root.winfo_reqheight())
            x = max(0, (self.root.winfo_screenwidth() - w) // 2)
            y = max(0, (self.root.winfo_screenheight() - h) // 3)
            self.root.geometry("%dx%d+%d+%d" % (w, h, x, y))
        except Exception:
            pass

    def _init_tray(self):
        if not WIN32_OK:
            self._tray_error = "当前系统不支持 Win32 托盘"
            self.tray_available = False
            return
        self._ico_path = _ensure_icon_file()
        if self._ico_path:
            try:
                self.root.iconbitmap(self._ico_path)
            except Exception:
                pass
        try:
            self.tray = TrayIcon(
                ico_path=self._ico_path,
                tooltip="大面聊天 · 已停止",
                is_running=lambda: self._ui_running,
                on_action=lambda action: self._ui_queue.put(("tray", action)),
                on_status=lambda status, err: self._ui_queue.put(
                    ("tray_ready",) if status == "ready" else ("tray_failed", err)
                ),
            )
            self.tray.start()
        except Exception as exc:
            self.tray = None
            self.tray_available = False
            self._tray_error = str(exc)

    def _set_tray_tooltip(self, text):
        if self.tray is not None:
            try:
                self.tray.set_tooltip(text)
            except Exception:
                pass

    # 状态 / 控件

    def _set_status(self, text, kind="stopped"):
        try:
            self.status_var.set(text)
            self.status_label.configure(fg=_STATUS_COLORS.get(kind, "#666666"))
        except Exception:
            pass

    def is_running(self):
        try:
            if self.proc is not None and self.proc.poll() is None:
                return True
        except Exception:
            return False
        return bool(self.external)

    def _update_controls(self):
        try:
            running = self.is_running()
            self._ui_running = running
            busy = self.busy is not None

            def set_state(btn, enabled):
                try:
                    btn.configure(state=("normal" if enabled else "disabled"))
                except Exception:
                    pass

            set_state(self.btn_start, (not busy) and (not running))
            set_state(self.btn_stop, not busy)
            set_state(self.btn_restart, not busy)
            set_state(self.btn_save, not busy)
            entry_state = "disabled" if busy else "normal"
            try:
                self.user_entry.configure(state=entry_state)
                self.admin_entry.configure(state=entry_state)
                self.admin_user_entry.configure(state=entry_state)
                self.admin_pwd_entry.configure(state=entry_state)
                self.admin_pwd2_entry.configure(state=entry_state)
            except Exception:
                pass
            set_state(self.btn_admin_account, not busy)
        except Exception:
            pass

    def _parse_ports(self):
        """从输入框解析端口；返回 (ports, err)，ports 为 (user, admin) 或 None。"""
        raw_user = self.user_entry.get().strip()
        raw_admin = self.admin_entry.get().strip()
        try:
            user = int(raw_user)
            admin = int(raw_admin)
        except ValueError:
            return None, "端口必须为整数"
        if not (1 <= user <= 65535 and 1 <= admin <= 65535):
            return None, "端口范围必须在 1-65535 之间"
        if user == admin:
            return None, "用户端口与后台端口不能相同"
        return (user, admin), None

    def _persist_config(self, user, admin):
        try:
            CONFIG_FILE.write_text(
                json.dumps(
                    {"userPort": int(user), "adminPort": int(admin)},
                    ensure_ascii=False, indent=2
                ) + "\n",
                encoding="utf-8",
            )
            return True
        except Exception as exc:
            self.tip_var.set("写入端口配置失败：%s" % exc)
            return False

    def save_config(self):
        if self.busy is not None:
            self.tip_var.set("正在执行服务操作，请稍候…")
            return
        ports, err = self._parse_ports()
        if err:
            messagebox.showerror("端口无效", err, parent=self.root)
            return
        user, admin = ports
        if user == self.cfg.get("userPort") and admin == self.cfg.get("adminPort"):
            self.tip_var.set("端口配置未修改。")
            return
        if not self._persist_config(user, admin):
            messagebox.showerror("保存失败", "写入 wxadmin.json 失败。", parent=self.root)
            return
        self.cfg = {"userPort": user, "adminPort": admin}
        if self.is_running():
            if messagebox.askyesno(
                "端口已保存",
                "端口配置已保存。\n是否立即重启服务使新端口生效？",
                parent=self.root,
            ):
                self.restart_service()
            else:
                self.tip_var.set(
                    "端口配置已保存（用户站 %d，后台 %d），重启服务后生效。" % (user, admin)
                )
        else:
            self.tip_var.set(
                "端口配置已保存：用户站 %d，后台 %d。点击“启动服务”生效。" % (user, admin)
            )

    # 超级管理员账号（Web 后台登录）

    def _refresh_superadmin_status(self):
        ok, username, err = _read_superadmin_info()
        try:
            if not ok:
                self.admin_status_var.set("账号文件异常：%s（重新配置即可修复）" % (err or "无法读取"))
                self.admin_status_label.configure(fg=_STATUS_COLORS["error"])
            elif username:
                self.admin_status_var.set("已配置：%s（修改后点击“配置并生效”会重置该账号）" % username)
                self.admin_status_label.configure(fg=_STATUS_COLORS["running"])
            else:
                self.admin_status_var.set("尚未配置（填写用户名和密码后点击“配置并生效”）")
                self.admin_status_label.configure(fg=_STATUS_COLORS["busy"])
        except Exception:
            pass

    def configure_superadmin(self):
        if self.busy is not None:
            self.tip_var.set("正在执行服务操作，请稍候…")
            return
        username = self.admin_user_var.get().strip()
        password = self.admin_pwd_var.get()
        password2 = self.admin_pwd2_var.get()
        if not _valid_admin_username(username):
            messagebox.showerror(
                "用户名无效",
                "用户名需为 3-32 位字母开头，仅可包含字母、数字、下划线、点或短横线。",
                parent=self.root,
            )
            return
        perr = _validate_admin_password(password)
        if perr:
            messagebox.showerror("密码无效", perr, parent=self.root)
            return
        if password != password2:
            messagebox.showerror("密码不一致", "两次输入的密码不一致。", parent=self.root)
            return
        ports, err = self._parse_ports()
        if err:
            messagebox.showerror("端口无效", err, parent=self.root)
            return
        if not EXE_FILE.exists():
            messagebox.showwarning(
                "缺少程序", "未找到 wechatweb.exe，请确认 wechatweb.exe 位于本程序同一目录。",
                parent=self.root,
            )
            return
        user, admin = ports
        # 端口有改动则先保存，后续停服/启动按同一组端口执行
        if user != self.cfg.get("userPort") or admin != self.cfg.get("adminPort"):
            if not self._persist_config(user, admin):
                messagebox.showerror("保存失败", "写入 wxadmin.json 失败。", parent=self.root)
                return
            self.cfg = {"userPort": user, "adminPort": admin}

        self._epoch += 1
        self._auto_restart = False
        self.busy = "configuring"
        self.desired_running = True
        self._set_status("配置中…", "busy")
        self.tip_var.set("正在写入超级管理员账号并应用（服务会自动重启）…")
        self._update_controls()
        self._set_tray_tooltip("大面聊天 · 配置中")
        threading.Thread(
            target=self._configure_superadmin_worker,
            args=(username, password, user, admin),
            daemon=True,
        ).start()

    def _configure_superadmin_worker(self, username, password, user, admin):
        """工作线程：停服 → 用 Go 同源逻辑写账号文件 → 启动服务，使配置立即生效。"""
        start_result = None
        try:
            was_running = self.is_running()
            if was_running:
                # 必须先停服再写账号文件：1) 避免运行中的后端用内存旧账号覆盖新文件；
                stop_ok, stop_msg = self._do_stop()
                if not stop_ok:
                    self._ui_queue.put((
                        "configure_done", False,
                        "停止服务失败，未写入账号配置：%s" % stop_msg,
                        None, "", username,
                    ))
                    return
            ok, msg, action = _run_gui_set_superadmin(username, password)
            if ok:
                # 配置完成后统一拉起服务，确保“配置即生效”
                time.sleep(0.25)
                start_result = self._do_start(user, admin)
            elif was_running:
                # 写入失败：尽量把原本运行中的服务恢复起来
                time.sleep(0.25)
                start_result = self._do_start(user, admin)
            self._ui_queue.put(("configure_done", bool(ok), str(msg), start_result, action, username))
        except Exception as exc:
            self._ui_queue.put((
                "configure_done", False, "配置异常：%s" % exc, start_result, "", username,
            ))

    def _on_configure_done(self, ok, msg, start_result, action, username):
        self.busy = None
        if ok:
            # 成功后立刻清空密码输入框，不保留明文
            self.admin_pwd_var.set("")
            self.admin_pwd2_var.set("")
        self._refresh_superadmin_status()

        started_ok = False
        start_err = ""
        if start_result is not None:
            kind, data = start_result
            if kind in ("ok", "external"):
                self._apply_start_result(kind, data)
                self.desired_running = True
                started_ok = True
            else:
                start_err = str(data)

        if ok:
            word = "已创建" if action == "created" else "已更新"
            if started_ok:
                self.tip_var.set("超级管理员账号%s并已生效：%s" % (word, username))
                messagebox.showinfo(
                    "配置成功",
                    "超级管理员账号%s并已生效。\n用户名：%s\n\n请使用该账号登录 Web 后台；旧密码与旧登录会话已全部失效。"
                    % (word, username),
                    parent=self.root,
                )
                return
            if start_err:
                self.proc = None
                self.external = False
                self.external_pid = None
                self.active_ports = None
                self.desired_running = False
                self._set_status("已停止", "stopped")
                self.pid_var.set("-")
                self._update_controls()
                self._set_tray_tooltip("大面聊天 · 已停止")
                self.tip_var.set("超级管理员账号%s并已保存，但服务启动失败：%s" % (word, start_err))
                messagebox.showwarning(
                    "账号已保存，但服务未启动",
                    "超级管理员账号%s并已保存，但服务未能启动：\n%s\n\n请解决后点击“启动服务”。"
                    % (word, start_err),
                    parent=self.root,
                )
                return
            self._update_controls()
            self.tip_var.set("超级管理员账号%s并已保存。" % word)
            return

        # 失败：同步界面为真实状态并提示
        if not self.is_running():
            self.proc = None
            self.external = False
            self.external_pid = None
            self.active_ports = None
            self.desired_running = False
            self._set_status("已停止", "stopped")
            self.pid_var.set("-")
            self._set_tray_tooltip("大面聊天 · 已停止")
        else:
            self.pid_var.set(
                str(self.proc.pid) if (self.proc is not None and self.proc.poll() is None)
                else (str(self.external_pid) if self.external_pid is not None else "-")
            )
        self.tip_var.set(msg)
        self._update_controls()
        messagebox.showerror("配置超级管理员失败", msg, parent=self.root)

    # 日志文件句柄（静默记录，不展示）

    def _open_log_handle(self):
        try:
            LOG_DIR.mkdir(parents=True, exist_ok=True)
            if LOG_FILE.exists() and LOG_FILE.stat().st_size > MAX_LOG_BYTES:
                backup = LOG_FILE.with_name("console.1.log")
                try:
                    if backup.exists():
                        backup.unlink()
                    LOG_FILE.replace(backup)
                except Exception:
                    try:
                        LOG_FILE.write_bytes(b"")
                    except Exception:
                        pass
            self._close_log_handle()
            self.log_handle = open(LOG_FILE, "ab")
        except Exception:
            self.log_handle = None
        return self.log_handle

    def _close_log_handle(self):
        handle = self.log_handle
        self.log_handle = None
        if handle is not None:
            try:
                handle.close()
            except Exception:
                pass

    # 启动 / 停止 / 重启

    def start_service(self, auto=False):
        if self.busy is not None:
            return
        if self.is_running():
            return
        if not auto:
            self._auto_restart = False
            self._epoch += 1

        ports, err = self._parse_ports()
        if err:
            if auto:
                self._handle_auto_failure(err)
            else:
                self.tip_var.set(err)
                messagebox.showerror("端口无效", err, parent=self.root)
            return
        user, admin = ports

        if not EXE_FILE.exists():
            msg = "未找到 wechatweb.exe，请确认 wechatweb.exe 位于本程序同一目录。"
            if auto:
                self._handle_auto_failure(msg)
            else:
                self.tip_var.set("缺少 wechatweb.exe")
                messagebox.showwarning("缺少程序", msg, parent=self.root)
            return

        # 启动时同步写入端口配置，保证 停止.bat 与运行中的端口一致
        self.cfg = {"userPort": user, "adminPort": admin}
        self._persist_config(user, admin)

        self._auto_restart = bool(auto)
        self.busy = "starting"
        self.desired_running = True
        self._set_status("启动中…", "busy")
        self.tip_var.set("正在检查端口并拉起服务…")
        self._update_controls()
        self._set_tray_tooltip("大面聊天 · 启动中")
        threading.Thread(target=self._start_worker, args=(user, admin), daemon=True).start()

    def _start_worker(self, user, admin):
        try:
            kind, data = self._do_start(user, admin)
        except Exception as exc:
            kind, data = "error", "启动异常：%s" % exc
        self._ui_queue.put(("start_done", kind, data))

    def _do_start(self, user, admin):
        """阻塞式启动流程（在工作线程执行），返回 (kind, data)。

        kind: "ok" -> (user, admin, pid)；"external" -> (user, admin, pid)；"error" -> 错误文案。
        """
        # 1) 端口上是否已有本项目的 wechatweb.exe 在运行（健康检查通过）→ 接管状态，不重复拉起
        if _health_ok(user, 1.2) and _admin_alive(admin, 1.2):
            pid = _first_listening_pid(user)
            if pid is not None and _is_project_wechatweb(pid):
                # 旧进程跑的可能是升级前的 wechatweb.exe：自动结束并用新程序启动，避免“启动了但代码没生效”
                if _binary_newer_than_pid(pid):
                    _force_kill_pid(pid)
                    _wait_port_closed(user, 3.0)
                    _wait_port_closed(admin, 3.0)
                else:
                    return ("external", (user, admin, pid))
            else:
                return (
                    "error",
                    "用户端口 %d 已有其他程序在响应（PID %s），请先停止或更换端口。"
                    % (user, pid if pid is not None else "未知"),
                )

        # 2) 端口占用检查（包含已无响应的旧 wechatweb.exe 实例：结束后自动用新程序启动）
        for label, port in (("用户端口", user), ("后台端口", admin)):
            pids = _listening_pids(port)
            if pids:
                pid = min(pids)
                info = _proc_info(pid)
                if (info and info[0].lower() == "wechatweb.exe"
                        and _is_project_wechatweb(pid)):
                    _force_kill_pid(pid)
                    if _wait_port_closed(port, 3.0):
                        continue
                    return (
                        "error",
                        "%s %d 仍被旧 wechatweb.exe（PID %d）占用，请稍后重试或手动结束该进程。"
                        % (label, port, pid),
                    )
                if info and info[0].lower() == "wechatweb.exe":
                    return (
                        "error",
                        "%s %d 已被其他目录的 wechatweb.exe（PID %d）占用，请先停止它或更换端口。"
                        % (label, port, pid),
                    )
                desc = ("%s，PID %d" % (info[0], pid)) if info else ("PID %d" % pid)
                return (
                    "error",
                    "%s %d 已被其他程序占用（%s），请更换端口。" % (label, port, desc),
                )

        # 3) 拉起 Go 后端
        log_handle = self._open_log_handle()
        env = _clean_child_env()
        env["WX_LISTEN"] = "0.0.0.0:%d" % user
        env["WX_ADMIN_LISTEN"] = "127.0.0.1:%d" % admin
        env["WX_SHUTDOWN_TOKEN"] = self.token
        flags = CREATE_NO_WINDOW | CREATE_NEW_PROCESS_GROUP
        si = _hidden_startupinfo()
        try:
            proc = subprocess.Popen(
                [str(EXE_FILE)],
                cwd=str(BASE_DIR),
                env=env,
                stdin=subprocess.DEVNULL,
                stdout=(log_handle if log_handle is not None else subprocess.DEVNULL),
                stderr=subprocess.STDOUT,
                creationflags=flags,
                startupinfo=si,
            )
        except Exception as exc:
            self._close_log_handle()
            return ("error", "无法启动 wechatweb.exe：%s" % exc)

        self.proc = proc

        # 4) 等待健康检查（最长 12 秒）
        deadline = time.monotonic() + 12.0
        while time.monotonic() < deadline:
            rc = proc.poll()
            if rc is not None:
                if self.proc is proc:
                    self.proc = None
                self._close_log_handle()
                tail = _read_log_last_line()
                hint = (" 日志末行：%s" % tail) if tail else ""
                return (
                    "error",
                    "服务启动失败（退出码 %s）。%s%s" % (rc, _exit_code_hint(rc), hint),
                )
            if _health_ok(user, 0.8) and _admin_alive(admin, 0.8):
                return ("ok", (user, admin, proc.pid))
            time.sleep(0.25)

        # 5) 超时仍不健康：终止进程，避免留下半死状态
        self._stop_owned_blocking(proc, admin)
        if self.proc is proc:
            self.proc = None
        self._close_log_handle()
        return (
            "error",
            "服务启动后 12 秒内健康检查未通过，已终止进程。请确认端口 %d / %d 可用。" % (user, admin),
        )

    def stop_service(self):
        if self.busy is not None:
            self.tip_var.set("正在执行服务操作，请稍候…")
            return
        self._epoch += 1
        self._auto_restart = False
        self.busy = "stopping"
        self.desired_running = False
        self._set_status("停止中…", "busy")
        self.tip_var.set("正在停止服务…")
        self._update_controls()
        self._set_tray_tooltip("大面聊天 · 停止中")
        threading.Thread(target=self._stop_worker, daemon=True).start()

    def _stop_worker(self):
        try:
            ok, msg = self._do_stop()
        except Exception as exc:
            ok, msg = False, "停止异常：%s" % exc
        self._ui_queue.put(("stop_done", ok, msg))

    def _stop_owned_blocking(self, proc, admin_port):
        """优雅停止本 GUI 拉起的子进程；返回 (ok, note)。"""
        if proc is None:
            return True, ""
        try:
            if proc.poll() is not None:
                return True, ""
        except Exception:
            return True, ""
        req_res = _try_graceful_shutdown(admin_port, self.token) if admin_port else False
        if req_res is True or req_res is None:
            # True：服务端已确认；None：请求已送达但连接先断（服务端可能正在退出）。两种情况都先给 Go 一个等待在途请求 + SQLite 收尾退出的窗口，超时再走强制停止。
            if _wait_proc(proc, 8.0):
                return True, "已优雅停止"
        if proc.poll() is None:
            try:
                proc.terminate()
            except Exception:
                pass
            if _wait_proc(proc, 3.0):
                return True, "已强制停止"
            try:
                proc.kill()
            except Exception:
                pass
            if _wait_proc(proc, 3.0):
                return True, "已强制停止"
            return False, "进程未能退出（PID %s）" % getattr(proc, "pid", "?")
        return True, "已停止"

    def _do_stop(self):
        """阻塞式停止流程（在工作线程执行），返回 (ok, message)。"""
        notes = []
        ports_to_check = set()
        if self.active_ports:
            try:
                ports_to_check.update(int(p) for p in self.active_ports)
            except Exception:
                pass
        try:
            ports_to_check.add(int(self.cfg.get("userPort")))
            ports_to_check.add(int(self.cfg.get("adminPort")))
        except Exception:
            pass

        ok_all = True
        admin_port = self.active_ports[1] if self.active_ports else self.cfg.get("adminPort")
        proc = self.proc
        if proc is not None:
            ok, note = self._stop_owned_blocking(proc, admin_port)
            if note:
                notes.append(note)
            if not ok:
                ok_all = False
            self.proc = None
            self.external = False
            self.external_pid = None
            self._close_log_handle()
        else:
            # 外部实例：按端口找监听 PID，仅结束本项目目录下的 wechatweb.exe
            visited = set()
            killed = []
            skipped = []
            for port in sorted(ports_to_check):
                for pid in _listening_pids(port):
                    if pid in visited:
                        continue
                    visited.add(pid)
                    if _is_project_wechatweb(pid):
                        # 先尝试优雅停止（触发后端把待落盘数据写入 SQLite 并 checkpoint），失败再强杀
                        res = _try_graceful_shutdown(admin_port, self.token) if admin_port else False
                        stopped = False
                        if res is True or res is None:
                            stopped = _wait_pid_gone(pid, 8.0)
                        if stopped:
                            killed.append("PID %d（端口 %d，已优雅停止）" % (pid, port))
                        elif _force_kill_pid(pid):
                            killed.append("PID %d（端口 %d）" % (pid, port))
                        else:
                            skipped.append("PID %d 无法结束" % pid)
                    else:
                        info = _proc_info(pid)
                        name = info[0] if info else "未知进程"
                        skipped.append("端口 %d 被其他程序 %s（PID %d）占用" % (port, name, pid))
            if killed:
                notes.append("已停止外部实例：" + "、".join(killed))
            elif skipped:
                notes.append("未停止任何进程：" + "；".join(skipped))
            else:
                notes.append("服务未在运行")
            self.external = False
            self.external_pid = None

        for port in sorted(ports_to_check):
            if not _wait_port_closed(port, 3.0):
                for pid in _listening_pids(port):
                    if _is_project_wechatweb(pid):
                        ok_all = False
                        notes.append("端口 %d 仍被 wechatweb.exe（PID %d）占用" % (port, pid))
                        break
        self.active_ports = None
        self.desired_running = False
        self.crash_restarts = []
        return ok_all, ("；".join(notes) if notes else "服务已停止")

    def restart_service(self):
        if self.busy is not None:
            self.tip_var.set("正在执行服务操作，请稍候…")
            return
        ports, err = self._parse_ports()
        if err:
            messagebox.showerror("端口无效", err, parent=self.root)
            return
        user, admin = ports
        if not EXE_FILE.exists():
            messagebox.showwarning(
                "缺少程序", "未找到 wechatweb.exe，请确认 wechatweb.exe 位于本程序同一目录。",
                parent=self.root,
            )
            return
        self._epoch += 1
        self.cfg = {"userPort": user, "adminPort": admin}
        self._persist_config(user, admin)
        self._auto_restart = False
        self.busy = "restarting"
        self.desired_running = True
        self._set_status("重启中…", "busy")
        self.tip_var.set("正在重启服务…")
        self._update_controls()
        self._set_tray_tooltip("大面聊天 · 重启中")
        threading.Thread(target=self._restart_worker, args=(user, admin), daemon=True).start()

    def _restart_worker(self, user, admin):
        try:
            self._do_stop()
            time.sleep(0.4)
            kind, data = self._do_start(user, admin)
        except Exception as exc:
            kind, data = "error", "重启异常：%s" % exc
        self._ui_queue.put(("restart_done", kind, data))

    # 事件处理（Tk 主线程）

    def _drain_queue(self):
        try:
            while True:
                try:
                    item = self._ui_queue.get_nowait()
                except queue.Empty:
                    break
                try:
                    self._handle_event(item)
                except Exception as exc:
                    self.tip_var.set("操作异常：%s" % exc)
                    _append_gui_error("处理事件 %r 异常：%r" % (item[:1], exc))
        finally:
            if self._alive:
                try:
                    self.root.after(100, self._drain_queue)
                except Exception:
                    pass

    def _handle_event(self, item):
        name = item[0]
        if name == "tray":
            self._on_tray_action(item[1])
        elif name == "tray_ready":
            self.tray_available = True
            self.hint_var.set(
                "关闭窗口后程序将最小化到系统托盘继续运行，服务不受影响；右键托盘图标可退出（退出时会同时停止服务）。"
            )
            if self._ui_running:
                ports = self.active_ports or (self.cfg["userPort"], self.cfg["adminPort"])
                self._set_tray_tooltip("大面聊天 · 运行中（:%d）" % ports[0])
            else:
                self._set_tray_tooltip("大面聊天 · 已停止")
        elif name == "tray_failed":
            self.tray_available = False
            self._tray_error = str(item[1] if len(item) > 1 else "")
            self.hint_var.set(
                "系统托盘不可用：关闭窗口时将自动停止服务并退出管理面板。"
            )
        elif name == "start_done":
            self.busy = None
            self._apply_start_result(item[1], item[2])
        elif name == "restart_done":
            self.busy = None
            self._apply_start_result(item[1], item[2])
        elif name == "stop_done":
            self._on_stop_done(bool(item[1]), str(item[2]))
        elif name == "configure_done":
            self._on_configure_done(
                bool(item[1]), str(item[2]), item[3], str(item[4]), str(item[5])
            )
        elif name == "external_dead":
            self._on_external_dead()

    def _apply_start_result(self, kind, data):
        if kind == "ok":
            user, admin, pid = data
            self._auto_restart = False
            self.external = False
            self.external_pid = None
            self.active_ports = (int(user), int(admin))
            self._set_status("运行中", "running")
            self.pid_var.set(str(pid))
            lan = _lan_ipv4_addresses()
            if lan:
                self.tip_var.set(
                    "用户站 本机 http://127.0.0.1:%d/  ｜  手机/局域网 http://%s:%d/  ｜  Web 后台 http://127.0.0.1:%d/"
                    % (user, lan[0], user, admin)
                )
            else:
                self.tip_var.set(
                    "用户站 http://127.0.0.1:%d/  ｜  Web 后台 http://127.0.0.1:%d/"
                    % (user, admin)
                )
            self._update_controls()
            self._set_tray_tooltip("大面聊天 · 运行中（:%d）" % user)
            return
        if kind == "external":
            user, admin, pid = data
            self._auto_restart = False
            self.proc = None
            self.external = True
            self.external_pid = pid
            self.active_ports = (int(user), int(admin))
            self._set_status("运行中（外部进程）", "running")
            self.pid_var.set(str(pid) if pid is not None else "未知")
            self.tip_var.set(
                "检测到本服务已在端口 %d 运行（PID %s），已接管状态。"
                % (user, pid if pid is not None else "未知")
            )
            self._update_controls()
            self._set_tray_tooltip("大面聊天 · 运行中（:%d）" % user)
            return

        message = str(data)
        self.proc = None
        self.external = False
        self.external_pid = None
        self.active_ports = None
        was_auto = self._auto_restart
        self._auto_restart = False
        if was_auto:
            self._handle_auto_failure(message)
            return
        self.desired_running = False
        self._set_status("已停止", "stopped")
        self.pid_var.set("-")
        self.tip_var.set(message)
        self._update_controls()
        self._set_tray_tooltip("大面聊天 · 已停止")
        messagebox.showerror("启动服务失败", message, parent=self.root)

    def _on_stop_done(self, ok, message):
        self.busy = None
        self._auto_restart = False
        self.pid_var.set("-")
        self.tip_var.set(message)
        if self._exit_pending_stop:
            self._exit_pending_stop = False
            self._update_controls()
            if ok:
                self._finalize_exit()
            else:
                # 停止失败时不退出，避免服务残留在后台无法控制
                self._show_window()
                messagebox.showwarning("停止服务失败", "未能停止服务，管理面板保持打开。\n%s" % message, parent=self.root)
            return
        if ok:
            self._set_status("已停止", "stopped")
            self._set_tray_tooltip("大面聊天 · 已停止")
        else:
            self._set_status("停止未完成", "error")
            self._set_tray_tooltip("大面聊天 · 停止未完成")
        self._update_controls()
        if not ok:
            messagebox.showwarning("停止服务", message, parent=self.root)

    def _on_external_dead(self):
        if not self.external or self.busy is not None:
            return
        self.external = False
        self.external_pid = None
        self.active_ports = None
        self.desired_running = False
        self._set_status("已停止", "stopped")
        self.pid_var.set("-")
        self.tip_var.set("检测到外部服务实例已退出。")
        self._update_controls()
        self._set_tray_tooltip("大面聊天 · 已停止")

    def _schedule_auto_restart(self, delay, message):
        self._set_status("服务异常退出，等待自动重启…", "error")
        self.tip_var.set(message)
        self._update_controls()
        self._set_tray_tooltip("大面聊天 · 异常重启中")
        epoch = self._epoch

        def _retry():
            if self._epoch != epoch or self.busy is not None or self.is_running():
                return
            self.start_service(auto=True)

        try:
            self.root.after(int(max(0.2, delay) * 1000), _retry)
        except Exception:
            pass

    def _handle_auto_failure(self, message):
        now = time.time()
        self.crash_restarts = [t for t in self.crash_restarts if now - t < 60]
        self.crash_restarts.append(now)
        if len(self.crash_restarts) >= 4:
            self.desired_running = False
            self.busy = None
            self._set_status("已停止（异常退出）", "error")
            self.pid_var.set("-")
            self.tip_var.set(message)
            self._update_controls()
            self._set_tray_tooltip("大面聊天 · 已停止")
            messagebox.showwarning(
                "服务多次异常退出",
                "服务连续多次异常退出或启动失败，已停止自动重启。\n%s" % message,
                parent=self.root,
            )
            return
        self.busy = None
        self.desired_running = True
        self._schedule_auto_restart(
            2.0,
            "%s；2 秒后自动重启（第 %d 次）。" % (message, len(self.crash_restarts)),
        )

    def _handle_proc_exit(self, proc, rc):
        if proc is not self.proc:
            return
        self.proc = None
        self.active_ports = None
        self._close_log_handle()
        if self.busy is not None:
            return
        if not self.desired_running:
            self._set_status("已停止", "stopped")
            self.pid_var.set("-")
            if self.tip_var.get() in ("尚未启动", "正在检查端口并拉起服务…"):
                self.tip_var.set("服务已停止。")
            self._update_controls()
            self._set_tray_tooltip("大面聊天 · 已停止")
            return
        self._handle_auto_failure("子进程意外退出（退出码 %s）" % rc)

    def _poll(self):
        try:
            proc = self.proc
            if self.busy is None and proc is not None:
                rc = proc.poll()
                if rc is not None:
                    self._handle_proc_exit(proc, rc)
            if self.busy is None and self.external and not self._external_check_inflight:
                self._external_check_inflight = True
                threading.Thread(target=self._external_watch, daemon=True).start()
        except Exception as exc:
            _append_gui_error("轮询异常：%r" % (exc,))
        finally:
            if self._alive:
                try:
                    self.root.after(1500, self._poll)
                except Exception:
                    pass

    def _external_watch(self):
        try:
            if not self.external:
                return
            ports = self.active_ports or (self.cfg.get("userPort"), self.cfg.get("adminPort"))
            user = int(ports[0])
            alive = _health_ok(user, timeout=1.0)
            if not alive:
                alive = _port_open(user, timeout=0.35)
            if not alive:
                self._ui_queue.put(("external_dead",))
        except Exception:
            pass
        finally:
            self._external_check_inflight = False

    def _entry_ports_or_error(self):
        return self._parse_ports()

    def _resolve_open_port(self, index, site_label):
        """返回要打开的端口号；用户取消或端口无效时返回 None。"""
        if self.active_ports and self.is_running():
            return int(self.active_ports[index])
        ports, err = self._entry_ports_or_error()
        if err:
            messagebox.showerror("端口无效", err, parent=self.root)
            return None
        port = ports[index]
        if self.busy is not None or self.is_running():
            return port
        if not messagebox.askyesno(
            "服务未运行",
            "服务当前未运行，仍要打开%s http://127.0.0.1:%d/ 吗？" % (site_label, port),
            parent=self.root,
        ):
            return None
        return port

    def open_user_site(self):
        try:
            user = self._resolve_open_port(0, "用户站")
            if user is None:
                return
            webbrowser.open("http://127.0.0.1:%d/" % user)
        except Exception as exc:
            self.tip_var.set("打开用户站失败：%s" % exc)

    def open_admin_site(self):
        try:
            admin = self._resolve_open_port(1, " Web 后台")
            if admin is None:
                return
            webbrowser.open("http://127.0.0.1:%d/" % admin)
        except Exception as exc:
            self.tip_var.set("打开 Web 后台失败：%s" % exc)

    # 窗口显示 / 关闭 / 退出

    def _show_window(self):
        try:
            self.root.deiconify()
            self.root.state("normal")
            self.root.lift()
            self.root.attributes("-topmost", True)
            self.root.after(250, self._clear_topmost)
            self.root.focus_force()
        except Exception:
            pass

    def _clear_topmost(self):
        try:
            self.root.attributes("-topmost", False)
        except Exception:
            pass

    def _on_tray_action(self, action):
        if action == "restore":
            self._show_window()
        elif action == "start":
            self.start_service()
        elif action == "stop":
            self.stop_service()
        elif action == "open_user":
            self.open_user_site()
        elif action == "open_admin":
            self.open_admin_site()
        elif action == "exit":
            self.request_exit()

    def on_close(self):
        """点击窗口关闭按钮：有托盘时隐藏到托盘继续运行，否则走退出确认流程。"""
        if self.tray_available and not self._exit_pending_stop:
            try:
                self.root.withdraw()
            except Exception:
                pass
            if not self.hidden_hint_shown and self.tray is not None:
                self.hidden_hint_shown = True
                try:
                    self.tray.notify(
                        "大面聊天管理面板",
                        "程序仍在后台运行，服务不受影响。右键托盘图标可打开菜单或退出。",
                    )
                except Exception:
                    pass
            return
        self.request_exit()

    def request_exit(self):
        """退出管理面板（托盘菜单“退出”或无托盘时的关闭按钮）：始终先停止服务再退出。"""
        if self._exit_pending_stop:
            return
        if self.busy is not None:
            self._show_window()
            messagebox.showinfo(
                "请稍候", "正在执行服务操作，请等待完成后再退出。", parent=self.root
            )
            return
        if not self.is_running():
            self._finalize_exit()
            return
        # 托盘退出必须连同后端服务一起停止，避免服务脱离管理端在后台失去控制
        self._exit_pending_stop = True
        self.stop_service()

    def _finalize_exit(self, keep_server=False):
        self._alive = False
        self._epoch += 1
        if keep_server:
            # 服务继续保持后台运行：仅断开管理面板与子进程的关联，不发送任何停止信号
            self.proc = None
            self.external = False
            self.external_pid = None
        if self.tray is not None:
            try:
                self.tray.stop()
            except Exception:
                pass
        self._close_log_handle()
        try:
            self.root.destroy()
        except Exception:
            pass

    def _on_tk_exception(self, exc_type, exc_value, exc_tb):
        _append_gui_error("Tk 回调异常：%r" % (exc_value,))
        try:
            self.tip_var.set("界面操作异常：%s" % exc_value)
        except Exception:
            pass

def _hidden_startupinfo():
    if not IS_WINDOWS:
        return None
    try:
        si = subprocess.STARTUPINFO()
        si.dwFlags |= subprocess.STARTF_USESHOWWINDOW
        si.wShowWindow = 0
        return si
    except Exception:
        return None

def _hide_own_console():
    """双击 .py 启动时隐藏 Python 自带的黑色控制台窗口；从终端启动则不动终端。"""
    if not IS_WINDOWS:
        return
    try:
        k32 = ctypes.windll.kernel32
        u32 = ctypes.windll.user32
        hwnd = k32.GetConsoleWindow()
        if not hwnd:
            return
        buf = (ctypes.c_uint32 * 4)()
        count = k32.GetConsoleProcessList(buf, 4)
        if count <= 1:
            u32.ShowWindow(hwnd, 0)
    except Exception:
        pass

def _enable_dpi_awareness():
    """Windows 高分屏下让界面文字清晰（失败则忽略）。"""
    if not IS_WINDOWS:
        return
    try:
        ctypes.windll.shcore.SetProcessDpiAwareness(1)
    except Exception:
        try:
            ctypes.windll.user32.SetProcessDPIAware()
        except Exception:
            pass

def main():
    _hide_own_console()
    _enable_dpi_awareness()
    if not _acquire_single_instance():
        root = tk.Tk()
        root.withdraw()
        try:
            messagebox.showinfo(
                "大面聊天",
                "管理面板已在运行。\n请在系统托盘（任务栏右下角）找到图标并双击打开。",
            )
        finally:
            try:
                root.destroy()
            except Exception:
                pass
        return 0
    root = tk.Tk()
    AdminApp(root)
    root.mainloop()
    return 0

if __name__ == "__main__":
    try:
        sys.exit(main())
    except Exception as _exc:
        try:
            _append_gui_error("未捕获错误：%r" % (_exc,))
        except Exception:
            pass
        try:
            messagebox.showerror("程序异常", "管理面板发生未捕获错误：\n%s" % _exc)
        except Exception:
            if sys.stderr:
                sys.stderr.write("未捕获错误：%s\n" % _exc)
        sys.exit(1)