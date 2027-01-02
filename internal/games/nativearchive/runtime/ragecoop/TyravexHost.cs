// Keep lifecycle integration outside the original game implementation. The agent
// compiles this fixed entry point; no owner-selected assembly or installer runs.
using RageCoop.Core;
using RageCoop.Server;
using System;
using System.IO;
using System.Runtime.InteropServices;
using System.Threading;
using System.Xml;
using System.Xml.Serialization;

namespace Tyravex
{
    internal static class RageCoopHost
    {
        private static int Main(string[] args)
        {
            if (args.Length != 1 || args[0] != "/app/.native-ragecoop/server.xml")
                return 1;

            Settings settings;
            try
            {
                using var input = File.OpenRead(args[0]);
                if (input.Length > 65536) return 1;
                using var xml = XmlReader.Create(input, new XmlReaderSettings
                {
                    DtdProcessing = DtdProcessing.Prohibit,
                    XmlResolver = null,
                    MaxCharactersInDocument = 65536
                });
                settings = (Settings)new XmlSerializer(typeof(Settings)).Deserialize(xml);
                if (settings == null || settings.Port < 1024 || settings.Port > 65535
                    || settings.MaxPlayers < 1 || settings.MaxPlayers > 64
                    || settings.AutoUpdate || settings.AnnounceSelf || settings.UseZeroTier
                    || settings.UseP2P || settings.UseVoice) return 1;
            }
            catch
            {
                Console.Error.WriteLine("NATIVE_RAGECOOP_PRIVATE_CONFIGURATION_INVALID");
                return 1;
            }

            using var stop = new ManualResetEventSlim(false);
            // Docker signals and the console stop command converge on one normal
            // stop. A delayed or failed stop remains visible to the agent deadline.
            using var term = PosixSignalRegistration.Create(PosixSignal.SIGTERM,
                context => { context.Cancel = true; stop.Set(); });
            using var interrupt = PosixSignalRegistration.Create(PosixSignal.SIGINT,
                context => { context.Cancel = true; stop.Set(); });
            var logger = new Logger { UseConsole = true, Name = "Server", LogLevel = 1 };
            Server server = null;
            try
            {
                server = new Server(settings, logger);
                server.Start();
                Console.WriteLine("TYRAVEX_RAGECOOP_READY");
                var inputThread = new Thread(() =>
                {
                    while (!stop.IsSet)
                    {
                        var line = Console.ReadLine();
                        if (line == null) { stop.Wait(50); continue; }
                        if (line == "shutdown") { stop.Set(); return; }
                        // The shared bounded stdin relay is the only input source.
                        // This remains the game's chat/command API, never a shell.
                        if (line.Length > 1024) continue;
                        server.ChatMessageReceived("Server", line, null);
                    }
                }) { IsBackground = true, Name = "ragecoop-application-input" };
                inputThread.Start();
                stop.Wait();
                server.Stop();
                logger.Flush();
                Console.WriteLine("TYRAVEX_RAGECOOP_STOPPED");
                // Upstream also exits after stopping its listener and worker.
                // Its network library can retain background processing threads.
                Environment.Exit(0);
                return 0;
            }
            catch
            {
                Console.Error.WriteLine("NATIVE_RAGECOOP_APPLICATION_FAILED");
                return 1;
            }
        }
    }
}
