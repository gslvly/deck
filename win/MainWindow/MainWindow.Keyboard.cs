using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Linq;
using System.Runtime.InteropServices;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Controls.Primitives;
using System.Windows.Input;
using System.Windows.Interop;
using System.Windows.Media;
using System.Windows.Media.Imaging;
using System.Windows.Shapes;
using System.Windows.Threading;
using Microsoft.Terminal.Wpf;

namespace Deck
{
    internal sealed partial class MainWindow
    {
        private void OnThreadFilterMessage(ref MSG msg, ref bool handled)
        {
            if (handled || _closing) return;

            var ctrl = (GetKeyState(VkControl) & 0x8000) != 0;
            var shift = (GetKeyState(VkShift) & 0x8000) != 0;
            var alt = (GetKeyState(VkMenu) & 0x8000) != 0;

            if (msg.message == WmMouseWheel)
            {
                if (ctrl && !alt && IsPointOverActiveTerminal(msg.lParam))
                {
                    var delta = (short)((msg.wParam.ToInt64() >> 16) & 0xFFFF);
                    if (delta != 0)
                    {
                        handled = true;
                        SetTerminalFontSize(_terminalFontSize + (delta > 0 ? 1 : -1));
                    }
                }
                return;
            }

            if (!IsActive || (msg.message != WmKeyDown && msg.message != WmSysKeyDown)) return;

            var vk = msg.wParam.ToInt32();

            // Alt+1..9: switch to session 1..9 in active workspace
            if (alt && !ctrl && !shift && vk >= Vk1 && vk <= Vk9)
            {
                var idx = vk - Vk1;
                if (_activeWorkspace != null && idx < _activeWorkspace.Sessions.Count)
                {
                    handled = true;
                    ActivateSession(_activeWorkspace.Sessions[idx]);
                }
                return;
            }

            if (msg.message != WmKeyDown) return;

            // Session switching: Ctrl+Tab / Ctrl+Shift+Tab / Ctrl+PgUp / Ctrl+PgDn
            if (vk == VkTab && ctrl && !alt)
            {
                handled = true;
                CycleActiveWorkspaceSession(shift ? -1 : 1);
                return;
            }

            if ((vk == VkNext || vk == VkPrior) && ctrl && !shift && !alt)
            {
                handled = true;
                CycleActiveWorkspaceSession(vk == VkNext ? 1 : -1);
                return;
            }

            // Font size shortcuts: Ctrl+= / Ctrl+- / Ctrl+0 (and numpad)
            if (ctrl && !alt)
            {
                if (vk == VkOemPlus || vk == VkAdd)
                {
                    handled = true;
                    SetTerminalFontSize(_terminalFontSize + 1);
                    return;
                }
                if (vk == VkOemMinus || vk == VkSubtract)
                {
                    handled = true;
                    SetTerminalFontSize(_terminalFontSize - 1);
                    return;
                }
                if (!shift && (vk == Vk0 || vk == VkNumpad0))
                {
                    handled = true;
                    SetTerminalFontSize(TerminalThemes.DefaultFontSize);
                    return;
                }
            }

            // Global Ctrl+Shift shortcuts
            if (ctrl && shift && !alt)
            {
                if (vk == VkT)
                {
                    handled = true;
                    if (_activeWorkspace != null)
                    {
                        var cwd = _activeWorkspace.ActiveSession?.EffectiveCwd ?? _activeWorkspace.RootPath;
                        CreateSession(_activeWorkspace, cwd, activate: true);
                    }
                    return;
                }

                if (vk == VkO)
                {
                    handled = true;
                    ToggleAddWorkspaceBar();
                    return;
                }

                if (vk == VkW)
                {
                    handled = true;
                    if (_activeWorkspace?.ActiveSession != null)
                    {
                        TryCloseSession(_activeWorkspace.ActiveSession);
                    }
                    return;
                }

                if (vk == VkB)
                {
                    handled = true;
                    ToggleSidebar();
                    return;
                }
            }

            // 资源树有焦点：Ctrl+C 像资源管理器一样复制选中的文件/文件夹，绝不落到终端里变成 SIGINT
            if (vk == VkC && ctrl && !alt && !shift && IsSidebarKeyTarget && _selectedNode != null)
            {
                handled = true;
                CopySelectedNodeToClipboard();
                return;
            }

            // Terminal-scoped keys (do NOT hijack when typing inside Add-Workspace TextBox)
            var activeSession = _activeWorkspace?.ActiveSession;
            if (activeSession == null || activeSession.Exited || !IsActiveTerminalKeyTarget(msg.hwnd, activeSession))
            {
                return;
            }

            // Tab / Shift+Tab：绕过 WPF 直接派发给终端窗口。否则 WPF 的 KeyboardNavigation 会把它当成
            // 焦点切换（资源树可获得焦点后就有地方可跳），按键被吃掉，shell 补全收不到 Tab
            if (vk == VkTab && !ctrl && !alt)
            {
                handled = true;
                if (IsTerminalHwnd(msg.hwnd, activeSession))
                {
                    TranslateMessage(ref msg);
                    DispatchMessage(ref msg);
                }
                else
                {
                    activeSession.Connection?.WriteInput(shift ? "\x1b[Z" : "\t");
                }
                return;
            }

            // Ctrl+C / Ctrl+Shift+C: copy if text selected, otherwise send interrupt (Ctrl+C only)
            if (vk == VkC && ctrl && !alt)
            {
                if (HandleTerminalCopy(activeSession, forceCopyOnly: shift))
                {
                    handled = true;
                }
                return;
            }

            // Ctrl+V: paste text; if clipboard has an image (alone, or with "[图片]"-style placeholder text),
            // forward Ctrl+V (0x16) so Claude Code reads the image itself. Ctrl+Shift+V: text only.
            if (vk == VkV && ctrl && !alt)
            {
                handled = true;
                HandleTerminalPaste(activeSession, allowImageFallback: !shift);
                return;
            }

            // Shift+Enter: send ESC+CR (newline in Claude Code / readline)
            if (vk == VkReturn && shift && !ctrl && !alt)
            {
                handled = true;
                activeSession.Connection?.WriteInput("\x1b\r");
            }
        }

        private bool IsActiveTerminalKeyTarget(IntPtr msgHwnd, TerminalSession session)
        {
            if (session == null || session.Control == null) return false;
            if (_addWorkspaceInput != null && _addWorkspaceInput.IsKeyboardFocusWithin) return false;

            return IsTerminalHwnd(msgHwnd, session) || session.Control.IsKeyboardFocusWithin;
        }

        private static bool IsTerminalHwnd(IntPtr msgHwnd, TerminalSession session)
        {
            var host = session?.Control != null ? TerminalThemes.GetHwndHost(session.Control) : null;
            var termHwnd = host != null ? host.Handle : IntPtr.Zero;
            if (termHwnd == IntPtr.Zero || msgHwnd == IntPtr.Zero) return false;
            return msgHwnd == termHwnd || IsChild(termHwnd, msgHwnd);
        }

        private bool IsPointOverActiveTerminal(IntPtr lParam)
        {
            var session = _activeWorkspace?.ActiveSession;
            if (session == null || session.Control == null || session.Control.Visibility != Visibility.Visible)
            {
                return false;
            }

            var sx = (short)(lParam.ToInt64() & 0xFFFF);
            var sy = (short)((lParam.ToInt64() >> 16) & 0xFFFF);

            var host = TerminalThemes.GetHwndHost(session.Control);
            if (host != null && host.Handle != IntPtr.Zero && GetWindowRect(host.Handle, out var rect))
            {
                return sx >= rect.Left && sx <= rect.Right && sy >= rect.Top && sy <= rect.Bottom;
            }

            return false;
        }

        private bool HandleTerminalCopy(TerminalSession session, bool forceCopyOnly)
        {
            if (session?.Control == null) return forceCopyOnly;

            string selected = null;
            try
            {
                selected = session.Control.GetSelectedText();
            }
            catch (Exception ex)
            {
                Log.Error("GetSelectedText failed", ex);
            }

            if (!string.IsNullOrEmpty(selected))
            {
                CopyToClipboard(selected);
                Log.Info("Terminal copied selection: chars=" + selected.Length);
                return true;
            }

            // No selection: Ctrl+Shift+C stays a no-op (handled), plain Ctrl+C passes through as SIGINT
            return forceCopyOnly;
        }

        private void HandleTerminalPaste(TerminalSession session, bool allowImageFallback)
        {
            if (session == null || session.Exited || session.Connection == null) return;

            TryReadClipboard(out var text, out var hasImage);

            // 微信 / QQ / 飞书等复制图片时剪贴板同时带一段 "[图片]" 文字，这种按图片处理
            var placeholder = IsImagePlaceholderText(text);
            if (hasImage && allowImageFallback && (string.IsNullOrEmpty(text) || placeholder))
            {
                session.Connection.WriteInput("\x16");
                Log.Info(string.IsNullOrEmpty(text)
                    ? "Terminal clipboard image-only: forwarded Ctrl+V (0x16) to PTY"
                    : "Terminal clipboard image with placeholder text '" + text.Trim() + "': forwarded Ctrl+V (0x16) to PTY");
            }
            else if (!string.IsNullOrEmpty(text))
            {
                if (placeholder && allowImageFallback)
                {
                    // 占位文字但没认出图片：记下剪贴板格式，方便排查是哪种来源
                    Log.Info("Terminal paste placeholder text without image, formats=" + DescribeClipboardFormats());
                }
                var normalized = text.Replace("\r\n", "\r").Replace("\n", "\r");
                session.Connection.WriteInput(normalized);
                Log.Info("Terminal pasted text: chars=" + normalized.Length);
            }
        }

        private void SetTerminalFontSize(int targetSize, bool showBadge = true, bool persist = true)
        {
            var clamped = (short)Math.Max(TerminalThemes.MinFontSize, Math.Min(TerminalThemes.MaxFontSize, targetSize));
            var changed = clamped != _terminalFontSize;
            _terminalFontSize = clamped;

            if (persist)
            {
                _stateStore?.SetFontSize(_terminalFontSize);
            }

            if (changed)
            {
                foreach (var ws in _workspaces)
                {
                    foreach (var s in ws.Sessions)
                    {
                        if (s.Exited || s.Control == null) continue;
                        if (TerminalThemes.IsReady(s.Control))
                        {
                            TerminalThemes.ApplyCampbell(s.Control, _terminalFontSize);
                            s.AppliedFontSize = _terminalFontSize;
                            if (s.Control.Columns > 0 && s.Control.Rows > 0)
                            {
                                s.Connection?.Resize((uint)s.Control.Rows, (uint)s.Control.Columns);
                            }
                        }
                    }
                }
                Log.Info("Terminal font size updated to " + _terminalFontSize + "pt");
            }

            if (showBadge)
            {
                ShowFontSizeBadge();
            }
        }

        private void ShowFontSizeBadge()
        {
            if (_fontSizeBadge == null || _fontSizeBadgeText == null) return;
            _fontSizeBadgeText.Text = _terminalFontSize == TerminalThemes.DefaultFontSize
                ? string.Format("字号 {0}pt · 默认", _terminalFontSize)
                : string.Format("字号 {0}pt", _terminalFontSize);
            _fontSizeBadge.Visibility = Visibility.Visible;
            _fontBadgeTimer.Stop();
            _fontBadgeTimer.Start();
        }

        private void SetTerminalDropHighlight(bool hovering)
        {
            if (_terminalHostBorder == null) return;
            if (!Dispatcher.CheckAccess())
            {
                Dispatcher.BeginInvoke(new Action(() => SetTerminalDropHighlight(hovering)));
                return;
            }
            _terminalHostBorder.BorderBrush = hovering ? DarkTheme.AccentBrush : Brushes.Transparent;
        }

        private void OnTerminalHostDragOver(object sender, DragEventArgs e)
        {
            if (_activeWorkspace?.ActiveSession != null &&
                !_activeWorkspace.ActiveSession.Exited &&
                TerminalDropTarget.CanAcceptWpfData(e.Data))
            {
                e.Effects = DragDropEffects.Copy;
                SetTerminalDropHighlight(true);
            }
            else
            {
                e.Effects = DragDropEffects.None;
                SetTerminalDropHighlight(false);
            }
            e.Handled = true;
        }

        private void OnTerminalHostDrop(object sender, DragEventArgs e)
        {
            SetTerminalDropHighlight(false);
            var paths = TerminalDropTarget.ExtractPathsFromWpfData(e.Data);
            if (paths.Count > 0 && _activeWorkspace?.ActiveSession != null)
            {
                InsertPathsIntoSession(_activeWorkspace.ActiveSession, paths);
            }
            e.Handled = true;
        }

        private string InsertPathsIntoSession(TerminalSession session, IReadOnlyList<string> wslPaths)
        {
            if (session == null || session.Exited || session.Connection == null || wslPaths == null || wslPaths.Count == 0)
            {
                return "";
            }

            var cwd = session.EffectiveCwd;
            var formatted = new List<string>(wslPaths.Count);
            foreach (var raw in wslPaths)
            {
                if (string.IsNullOrWhiteSpace(raw)) continue;
                var relOrFull = WslPath.InsertForm(raw, cwd);
                formatted.Add(WslPath.ShellQuote(relOrFull));
            }
            if (formatted.Count == 0) return "";

            var payload = string.Join(" ", formatted) + " ";
            if (_activeWorkspace != session.Workspace || _activeWorkspace.ActiveSession != session)
            {
                ActivateSession(session);
            }
            session.Connection.WriteInput(payload);
            FocusActiveTerminal();
            Log.Info(string.Format("Inserted {0} path(s) into sid={1}: {2}", formatted.Count, session.Sid, payload.TrimEnd()));
            return payload;
        }
    }
}
