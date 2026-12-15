using System;
using System.Windows;

namespace Deck
{
    internal sealed class App : Application
    {
        [STAThread]
        public static int Main(string[] args)
        {
            AppDomain.CurrentDomain.UnhandledException += (_, e) =>
            {
                Log.Error("Unhandled domain exception", e.ExceptionObject as Exception);
            };

            JumpListManager.InitializeAppUserModelId();

            var config = DeckConfig.Load(args);
            using (var singleInstance = SingleInstance.Acquire(config.InstanceName))
            {
                if (!singleInstance.IsPrimary)
                {
                    Log.Info(string.Format("Secondary instance detected (instance={0}, cliWorkspaces={1}), forwarding to primary",
                        config.InstanceName, string.Join(", ", config.CliWorkspaces)));
                    var ok = singleInstance.ForwardToPrimary(config.CliWorkspaces);
                    Log.Info("Secondary instance forward complete: ok=" + ok);
                    return ok ? 0 : 1;
                }

                singleInstance.StartServer();

                var app = new App();
                DarkTheme.ApplyToApplication(app);

                app.DispatcherUnhandledException += (_, e) =>
                {
                    Log.Error("Unhandled dispatcher exception", e.Exception);
                    DarkTheme.ShowConfirm(null, "Deck 错误", "Deck 发生未处理异常：\n" + e.Exception.Message, "退出", true);
                    e.Handled = true;
                    app.Shutdown(1);
                };

                Log.Info(string.Format("Deck starting (primary, instance={0}, dataDir={1}, cliWorkspaces={2})",
                    config.InstanceName, config.DataDir, string.Join(", ", config.CliWorkspaces)));

                var stateStore = new StateStore(config.DataDir);
                stateStore.Load();

                var window = new MainWindow(config, stateStore, singleInstance);
                return app.Run(window);
            }
        }
    }
}
