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

            var app = new App();
            app.DispatcherUnhandledException += (_, e) =>
            {
                Log.Error("Unhandled dispatcher exception", e.Exception);
                MessageBox.Show("Deck 发生未处理异常：\n" + e.Exception.Message, "Deck",
                    MessageBoxButton.OK, MessageBoxImage.Error);
                e.Handled = true;
                app.Shutdown(1);
            };

            Log.Info("Deck starting");
            var config = DeckConfig.Load(args);
            var window = new MainWindow(config);
            return app.Run(window);
        }
    }
}
