using System;
using System.Collections;
using System.Collections.Concurrent;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using System.Web.Script.Serialization;

namespace Deck
{
    internal sealed class ReadyInfo
    {
        public string Home { get; set; } = "/";
        public string Shell { get; set; } = "bash";
        public string User { get; set; } = "";
        public string Distro { get; set; } = "";
        public int Pid { get; set; }
        public string GoVersion { get; set; } = "";
        public string Socket { get; set; } = "";
    }

    internal sealed class SpawnResult
    {
        public int Sid { get; set; }
        public int Pid { get; set; }
        public string Cwd { get; set; }
        public string Shell { get; set; }
    }

    internal sealed class DirEntry
    {
        public string Name { get; set; }
        public bool IsDir { get; set; }
        public bool IsLink { get; set; }
        public bool IsHidden { get; set; }
    }

    internal sealed class DirListResult
    {
        public string Path { get; set; }
        public List<DirEntry> Entries { get; set; } = new List<DirEntry>();
    }

    internal sealed class StatResult
    {
        public string Path { get; set; }
        public bool Exists { get; set; }
        public bool IsDir { get; set; }
    }

    /// <summary>bridge 的 read：文件开头一段（预览用）。</summary>
    internal sealed class FileReadResult
    {
        public string Path { get; set; }
        public long Size { get; set; }
        public long Mtime { get; set; }
        public bool Truncated { get; set; }
        public bool Binary { get; set; }
        public string Text { get; set; } = "";
        public byte[] Data { get; set; }
    }

    internal sealed class SessionProcInfo
    {
        public int Sid { get; set; }
        public bool Alive { get; set; }
        public string Cwd { get; set; }
        public string Fg { get; set; }
        public bool Busy { get; set; }
        public string Shell { get; set; }
    }

    internal sealed class BridgeSignalEvent
    {
        public int Sid { get; set; }
        public string Kind { get; set; }
        public string Source { get; set; }
        public string Title { get; set; }
        public string Message { get; set; }
        public string Subtype { get; set; }
        public string Tool { get; set; }
        public string Detail { get; set; }
    }
}
