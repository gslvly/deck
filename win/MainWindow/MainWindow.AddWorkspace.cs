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
        private void ToggleAddWorkspaceBar(bool forceShow = false)
        {
            if (!forceShow && _addWorkspaceBar.Visibility == Visibility.Visible)
            {
                HideAddWorkspaceBar();
                return;
            }
            _addWorkspaceError.Visibility = Visibility.Collapsed;
            _updatingAddInput = true;
            _addWorkspaceInput.Text = "";
            _updatingAddInput = false;
            _addWorkspacePlaceholder.Visibility = Visibility.Visible;
            _completionItems.Clear();
            _completionSelectedIndex = -1;
            _addWorkspaceBar.Visibility = Visibility.Visible;
            RefreshAddWorkspaceList();
            Dispatcher.BeginInvoke(DispatcherPriority.Input, new Action(() =>
            {
                _addWorkspaceInput.Focus();
            }));
        }

        /// <summary>从外面打开（资源管理器右键、命令行）失败时，在侧栏添加工作台栏里显示原因。</summary>
        private void ShowAddWorkspaceError(string err)
        {
            ToggleSidebar(forceVisible: true);
            ToggleAddWorkspaceBar(forceShow: true);
            _addWorkspaceError.Text = err;
            _addWorkspaceError.Visibility = Visibility.Visible;
        }

        private void HideAddWorkspaceBar()
        {
            _completionSeq++;
            _completionItems.Clear();
            _completionSelectedIndex = -1;
            _addWorkspaceBar.Visibility = Visibility.Collapsed;
            _addWorkspaceError.Visibility = Visibility.Collapsed;
            FocusActiveTerminal();
        }

        private static bool IsPathInput(string text)
        {
            if (string.IsNullOrEmpty(text)) return false;
            return text.StartsWith("~", StringComparison.Ordinal) || text.StartsWith("/", StringComparison.Ordinal);
        }

        private void OnAddWorkspaceInputTextChanged(object sender, TextChangedEventArgs e)
        {
            if (_updatingAddInput) return;
            _addWorkspacePlaceholder.Visibility = string.IsNullOrEmpty(_addWorkspaceInput.Text)
                ? Visibility.Visible
                : Visibility.Collapsed;
            _addWorkspaceError.Visibility = Visibility.Collapsed;
            RefreshAddWorkspaceList();
        }

        private async void OnAddWorkspaceInputPreviewKeyDown(object sender, KeyEventArgs e)
        {
            var raw = _addWorkspaceInput.Text.Trim();
            var pathMode = IsPathInput(raw);

            if (e.Key == Key.Escape)
            {
                e.Handled = true;
                HideAddWorkspaceBar();
                return;
            }

            if (e.Key == Key.Down || e.Key == Key.Up)
            {
                e.Handled = true;
                var delta = e.Key == Key.Down ? 1 : -1;
                if (pathMode && _completionItems.Count > 0)
                {
                    if (_completionSelectedIndex < 0)
                    {
                        _completionSelectedIndex = delta > 0 ? 0 : _completionItems.Count - 1;
                    }
                    else
                    {
                        _completionSelectedIndex = (_completionSelectedIndex + delta + _completionItems.Count) % _completionItems.Count;
                    }
                    RenderCompletionList();
                    ScrollSelectedAddItemIntoView(_completionSelectedIndex);
                }
                else if (!pathMode && _filteredRecents.Count > 0)
                {
                    if (_recentSelectedIndex < 0)
                    {
                        _recentSelectedIndex = delta > 0 ? 0 : _filteredRecents.Count - 1;
                    }
                    else
                    {
                        _recentSelectedIndex = (_recentSelectedIndex + delta + _filteredRecents.Count) % _filteredRecents.Count;
                    }
                    RenderRecentList();
                    ScrollSelectedAddItemIntoView(_recentSelectedIndex);
                }
                return;
            }

            if (e.Key == Key.Tab)
            {
                e.Handled = true;
                if (pathMode && _completionItems.Count > 0)
                {
                    var idx = _completionSelectedIndex >= 0 && _completionSelectedIndex < _completionItems.Count
                        ? _completionSelectedIndex
                        : 0;
                    var chosen = _completionItems[idx].TrimEnd('/') + "/";
                    SetAddWorkspaceInputText(chosen);
                }
                else if (!pathMode && _filteredRecents.Count > 0)
                {
                    var idx = _recentSelectedIndex >= 0 && _recentSelectedIndex < _filteredRecents.Count
                        ? _recentSelectedIndex
                        : 0;
                    var chosen = WslPath.Shorten(_filteredRecents[idx].Path, _bridge.Home).TrimEnd('/') + "/";
                    SetAddWorkspaceInputText(chosen);
                }
                return;
            }

            if (e.Key == Key.Enter)
            {
                e.Handled = true;
                await SubmitAddWorkspaceInputAsync();
            }
        }

        private void SetAddWorkspaceInputText(string text)
        {
            _updatingAddInput = true;
            _addWorkspaceInput.Text = text ?? "";
            _addWorkspaceInput.CaretIndex = _addWorkspaceInput.Text.Length;
            _updatingAddInput = false;
            _addWorkspacePlaceholder.Visibility = string.IsNullOrEmpty(_addWorkspaceInput.Text)
                ? Visibility.Visible
                : Visibility.Collapsed;
            _addWorkspaceError.Visibility = Visibility.Collapsed;
            RefreshAddWorkspaceList();
        }

        private async Task SubmitAddWorkspaceInputAsync()
        {
            var raw = _addWorkspaceInput.Text.Trim();
            string target = null;

            if (IsPathInput(raw))
            {
                if (_completionSelectedIndex >= 0 && _completionSelectedIndex < _completionItems.Count)
                {
                    target = _completionItems[_completionSelectedIndex];
                }
                else
                {
                    target = raw;
                }
            }
            else if (_recentSelectedIndex >= 0 && _recentSelectedIndex < _filteredRecents.Count)
            {
                target = _filteredRecents[_recentSelectedIndex].Path;
            }
            else if (!string.IsNullOrEmpty(raw))
            {
                target = raw;
            }

            if (string.IsNullOrWhiteSpace(target)) return;

            var err = await AddWorkspaceAsync(target, activate: true, recordRecent: true);
            if (err != null)
            {
                _addWorkspaceError.Text = err;
                _addWorkspaceError.Visibility = Visibility.Visible;
            }
            else
            {
                HideAddWorkspaceBar();
            }
        }

        private void RefreshAddWorkspaceList()
        {
            var raw = _addWorkspaceInput.Text.Trim();
            if (IsPathInput(raw))
            {
                _ = FetchPathCompletionsAsync(raw);
            }
            else
            {
                _completionSeq++;
                _completionItems.Clear();
                _completionSelectedIndex = -1;
                UpdateFilteredRecents(raw);
                RenderRecentList();
            }
        }

        private async Task FetchPathCompletionsAsync(string rawInput)
        {
            var seq = ++_completionSeq;
            var query = rawInput == "~" ? "~/" : rawInput;

            List<string> results;
            try
            {
                results = await _bridge.CompleteAsync(query);
            }
            catch (Exception ex)
            {
                Log.Error("Path completion failed for " + query, ex);
                results = new List<string>();
            }

            if (seq != _completionSeq || _closing || _addWorkspaceBar.Visibility != Visibility.Visible) return;

            _completionItems = results ?? new List<string>();
            _completionSelectedIndex = -1;
            RenderCompletionList();
        }

        private void UpdateFilteredRecents(string query)
        {
            var all = _stateStore != null ? _stateStore.GetRecentsSnapshot() : new List<RecentWorkspace>();
            var q = (query ?? "").Trim().ToLowerInvariant();
            if (string.IsNullOrEmpty(q))
            {
                _filteredRecents = all;
            }
            else
            {
                _filteredRecents = all.Where(r =>
                {
                    var name = WslPath.BaseName(r.Path).ToLowerInvariant();
                    var shortened = WslPath.Shorten(r.Path, _bridge.Home).ToLowerInvariant();
                    return name.Contains(q) || shortened.Contains(q) || r.Path.ToLowerInvariant().Contains(q);
                }).ToList();
            }

            if (_filteredRecents.Count == 0)
            {
                _recentSelectedIndex = -1;
            }
            else if (_recentSelectedIndex < 0 || _recentSelectedIndex >= _filteredRecents.Count)
            {
                _recentSelectedIndex = 0;
            }
        }
    }
}
