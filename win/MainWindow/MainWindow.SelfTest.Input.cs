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
        // =====================================================================
        // Stage 4 & 5: Polish verification (TODO 6)
        // Copy/Paste (selection vs interrupt, text vs image-only), Shift+Enter,
        // Font size (Ctrl+=/Ctrl+-/Ctrl+0/Ctrl+Wheel + persist), Icon,
        // Drag-and-drop path insertion, Window position/size persistence
        // =====================================================================

        private const uint InputMouse = 0;
        private const uint InputKeyboard = 1;
        private const uint KeyEventFKeyUp = 0x0002;
        private const uint MouseEventFMove = 0x0001;
        private const uint MouseEventFLeftDown = 0x0002;
        private const uint MouseEventFLeftUp = 0x0004;
        private const uint MouseEventFWheel = 0x0800;
        private const uint MouseEventFAbsolute = 0x8000;
        private const uint MouseEventFVirtualDesk = 0x4000;
        private const int SmXVirtualScreen = 76;
        private const int SmYVirtualScreen = 77;
        private const int SmCxVirtualScreen = 78;
        private const int SmCyVirtualScreen = 79;

        [StructLayout(LayoutKind.Sequential)]
        private struct INPUT
        {
            public uint type;
            public INPUTUNION U;
        }

        [StructLayout(LayoutKind.Explicit)]
        private struct INPUTUNION
        {
            [FieldOffset(0)] public MOUSEINPUT mi;
            [FieldOffset(0)] public KEYBDINPUT ki;
            [FieldOffset(0)] public HARDWAREINPUT hi;
        }

        [StructLayout(LayoutKind.Sequential)]
        private struct MOUSEINPUT
        {
            public int dx;
            public int dy;
            public uint mouseData;
            public uint dwFlags;
            public uint time;
            public IntPtr dwExtraInfo;
        }

        [StructLayout(LayoutKind.Sequential)]
        private struct KEYBDINPUT
        {
            public ushort wVk;
            public ushort wScan;
            public uint dwFlags;
            public uint time;
            public IntPtr dwExtraInfo;
        }

        [StructLayout(LayoutKind.Sequential)]
        private struct HARDWAREINPUT
        {
            public uint uMsg;
            public ushort wParamL;
            public ushort wParamH;
        }

        [DllImport("user32.dll", SetLastError = true)]
        private static extern uint SendInput(uint nInputs, INPUT[] pInputs, int cbSize);

        [DllImport("user32.dll")]
        private static extern int GetSystemMetrics(int nIndex);

        [DllImport("user32.dll")]
        [return: MarshalAs(UnmanagedType.Bool)]
        private static extern bool SetCursorPos(int x, int y);

        private static INPUT KeyInput(ushort vk, bool keyUp)
        {
            return new INPUT
            {
                type = InputKeyboard,
                U = new INPUTUNION
                {
                    ki = new KEYBDINPUT
                    {
                        wVk = vk,
                        wScan = 0,
                        dwFlags = keyUp ? KeyEventFKeyUp : 0,
                        time = 0,
                        dwExtraInfo = IntPtr.Zero
                    }
                }
            };
        }

        private static void SendKeyChord(ushort vk, bool ctrl = false, bool shift = false, bool alt = false)
        {
            var inputs = new List<INPUT>();
            if (ctrl) inputs.Add(KeyInput((ushort)VkControl, false));
            if (shift) inputs.Add(KeyInput((ushort)VkShift, false));
            if (alt) inputs.Add(KeyInput((ushort)VkMenu, false));
            inputs.Add(KeyInput(vk, false));
            inputs.Add(KeyInput(vk, true));
            if (alt) inputs.Add(KeyInput((ushort)VkMenu, true));
            if (shift) inputs.Add(KeyInput((ushort)VkShift, true));
            if (ctrl) inputs.Add(KeyInput((ushort)VkControl, true));

            var arr = inputs.ToArray();
            var sent = SendInput((uint)arr.Length, arr, Marshal.SizeOf(typeof(INPUT)));
            if (sent != arr.Length)
            {
                throw new InvalidOperationException("SendInput sent " + sent + "/" + arr.Length + " err=" + Marshal.GetLastWin32Error());
            }
        }

        private static void SendCtrlWheelAt(int screenX, int screenY, int wheelDelta)
        {
            SetCursorPos(screenX, screenY);
            var inputs = new[]
            {
                KeyInput((ushort)VkControl, false),
                new INPUT
                {
                    type = InputMouse,
                    U = new INPUTUNION
                    {
                        mi = new MOUSEINPUT
                        {
                            dx = 0,
                            dy = 0,
                            mouseData = unchecked((uint)wheelDelta),
                            dwFlags = MouseEventFWheel,
                            time = 0,
                            dwExtraInfo = IntPtr.Zero
                        }
                    }
                },
                KeyInput((ushort)VkControl, true)
            };
            SendInput((uint)inputs.Length, inputs, Marshal.SizeOf(typeof(INPUT)));
        }

        private static void MouseDragScreen(int x1, int y1, int x2, int y2)
        {
            var vx = GetSystemMetrics(SmXVirtualScreen);
            var vy = GetSystemMetrics(SmYVirtualScreen);
            var vw = Math.Max(1, GetSystemMetrics(SmCxVirtualScreen));
            var vh = Math.Max(1, GetSystemMetrics(SmCyVirtualScreen));

            int NormX(int x) => (int)Math.Round((x - vx) * 65535.0 / Math.Max(1, vw - 1));
            int NormY(int y) => (int)Math.Round((y - vy) * 65535.0 / Math.Max(1, vh - 1));

            INPUT MouseAbs(int x, int y, uint flags) => new INPUT
            {
                type = InputMouse,
                U = new INPUTUNION
                {
                    mi = new MOUSEINPUT
                    {
                        dx = NormX(x),
                        dy = NormY(y),
                        mouseData = 0,
                        dwFlags = MouseEventFAbsolute | MouseEventFVirtualDesk | flags,
                        time = 0,
                        dwExtraInfo = IntPtr.Zero
                    }
                }
            };

            var start = new[]
            {
                MouseAbs(x1, y1, MouseEventFMove),
                MouseAbs(x1, y1, MouseEventFLeftDown)
            };
            SendInput((uint)start.Length, start, Marshal.SizeOf(typeof(INPUT)));
            Thread.Sleep(60);

            // Step smoothly so HwndTerminal registers selection drag
            for (var step = 1; step <= 6; step++)
            {
                var mx = x1 + (x2 - x1) * step / 6;
                var my = y1 + (y2 - y1) * step / 6;
                var mv = new[] { MouseAbs(mx, my, MouseEventFMove) };
                SendInput(1, mv, Marshal.SizeOf(typeof(INPUT)));
                Thread.Sleep(25);
            }

            var end = new[] { MouseAbs(x2, y2, MouseEventFLeftUp) };
            SendInput(1, end, Marshal.SizeOf(typeof(INPUT)));
        }

        private string GetSessionOutputSnapshot(TerminalSession session)
        {
            lock (_selfTestOutputs)
            {
                if (_selfTestOutputs.TryGetValue(session.Id, out var sb))
                {
                    lock (sb) return sb.ToString();
                }
            }
            return "";
        }

        private async Task<bool> WaitForSessionOutputAsync(TerminalSession session, string needle, int startOffset, int timeoutMs = 6000)
        {
            var deadline = Environment.TickCount + timeoutMs;
            while (Environment.TickCount < deadline)
            {
                var text = GetSessionOutputSnapshot(session);
                if (text.Length > startOffset && text.IndexOf(needle, startOffset, StringComparison.Ordinal) >= 0)
                {
                    return true;
                }
                await Task.Delay(80);
            }
            return false;
        }
    }
}
