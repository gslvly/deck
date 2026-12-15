using System;
using System.Collections.Generic;
using System.Threading.Tasks;
using Microsoft.Terminal.Wpf;

namespace Deck
{
    internal sealed class BridgeTerminalConnection : ITerminalConnection
    {
        private readonly BridgeClient _bridge;
        private readonly string _initialCwd;
        private readonly object _lock = new object();
        private readonly List<string> _pendingInput = new List<string>();

        private int _sid;
        private int _cols = 120;
        private int _rows = 30;
        private bool _started;
        private bool _closed;

        public event EventHandler<TerminalOutputEventArgs> TerminalOutput;
        public event Action<SpawnResult> SessionStarted;
        public event Action<int, string> SessionExited;
        public event Action<string> InputWritten;

        public int Sid
        {
            get { lock (_lock) return _sid; }
        }

        public bool IsClosed
        {
            get { lock (_lock) return _closed; }
        }

        public BridgeTerminalConnection(BridgeClient bridge, string initialCwd)
        {
            _bridge = bridge ?? throw new ArgumentNullException(nameof(bridge));
            _initialCwd = string.IsNullOrWhiteSpace(initialCwd) ? "~" : initialCwd;
        }

        public void Start()
        {
            lock (_lock)
            {
                if (_started || _closed) return;
                _started = true;
            }

            Task.Run(StartAsync);
        }

        private async Task StartAsync()
        {
            int cols, rows;
            lock (_lock)
            {
                cols = _cols;
                rows = _rows;
            }

            try
            {
                Log.Info(string.Format("Spawning PTY cwd={0} size={1}x{2}", _initialCwd, cols, rows));
                var res = await _bridge.SpawnAsync(_initialCwd, cols, rows).ConfigureAwait(false);

                List<string> queued = null;
                int latestCols, latestRows;
                bool closed;

                lock (_lock)
                {
                    closed = _closed;
                    if (!closed)
                    {
                        _sid = res.Sid;
                        if (_pendingInput.Count > 0)
                        {
                            queued = new List<string>(_pendingInput);
                            _pendingInput.Clear();
                        }
                    }
                    latestCols = _cols;
                    latestRows = _rows;
                }

                if (closed)
                {
                    _bridge.Kill(res.Sid);
                    return;
                }

                _bridge.AttachSession(res.Sid, OnData, OnExit);

                if (latestCols != cols || latestRows != rows)
                {
                    _bridge.Resize(res.Sid, latestCols, latestRows);
                }

                if (queued != null)
                {
                    foreach (var chunk in queued)
                    {
                        _bridge.Write(res.Sid, chunk);
                    }
                }

                SessionStarted?.Invoke(res);
            }
            catch (Exception ex)
            {
                Log.Error("Failed to start terminal session", ex);
                EmitOutput("\r\n\x1b[31m[Deck] 启动 WSL 会话失败: " + ex.Message + "\x1b[0m\r\n");
            }
        }

        public void WriteInput(string data)
        {
            if (string.IsNullOrEmpty(data)) return;

            int sid;
            lock (_lock)
            {
                if (_closed) return;
                sid = _sid;
                if (sid <= 0)
                {
                    _pendingInput.Add(data);
                    return;
                }
            }

            _bridge.Write(sid, data);
            InputWritten?.Invoke(data);
        }

        // Note: ITerminalConnection.Resize parameter order is (rows, columns)
        public void Resize(uint rows, uint columns)
        {
            var r = Math.Max(2, (int)rows);
            var c = Math.Max(2, (int)columns);

            int sid;
            lock (_lock)
            {
                if (_closed) return;
                if (_rows == r && _cols == c) return;
                _rows = r;
                _cols = c;
                sid = _sid;
            }

            if (sid > 0)
            {
                _bridge.Resize(sid, c, r);
            }
        }

        public void Close()
        {
            int sid;
            lock (_lock)
            {
                if (_closed) return;
                _closed = true;
                sid = _sid;
                _sid = 0;
                _pendingInput.Clear();
            }

            if (sid > 0)
            {
                _bridge.DetachSession(sid);
                _bridge.Kill(sid);
            }
        }

        private void OnData(string data)
        {
            if (!_closed && !string.IsNullOrEmpty(data))
            {
                EmitOutput(data);
            }
        }

        private void OnExit(int code, string signal)
        {
            lock (_lock)
            {
                _sid = 0;
            }
            SessionExited?.Invoke(code, signal);
        }

        private void EmitOutput(string data)
        {
            TerminalOutput?.Invoke(this, new TerminalOutputEventArgs(data));
        }
    }
}
