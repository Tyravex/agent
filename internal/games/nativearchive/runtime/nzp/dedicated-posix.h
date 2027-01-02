/* Tyravex POSIX dedicated-server I/O adapter.
 * Copyright (C) 2027 Tyravex contributors.
 * SPDX-License-Identifier: GPL-2.0-or-later
 * This adapter changes process I/O and shutdown only; game/protocol code is unchanged.
 */
#include <fcntl.h>
#include <signal.h>

static volatile sig_atomic_t tyravex_shutdown_requested;
static void TyravexSignalHandler(int signal_number)
{
    (void)signal_number;
    tyravex_shutdown_requested = 1;
}

static void TyravexInitializeDedicatedIO(void)
{
    struct sigaction action;
    int flags = fcntl(STDIN_FILENO, F_GETFL, 0);
    if (flags >= 0)
        fcntl(STDIN_FILENO, F_SETFL, flags | O_NONBLOCK);
    memset(&action, 0, sizeof(action));
    action.sa_handler = TyravexSignalHandler;
    sigemptyset(&action.sa_mask);
    sigaction(SIGTERM, &action, NULL);
    sigaction(SIGINT, &action, NULL);
}

static char *TyravexDedicatedConsoleInput(void)
{
    static char line[1024];
    static size_t length;
    static int discarding;
    size_t budget = 2048;
    unsigned char character;
    /* A partial line must never stall the game loop; overlong lines are dropped whole. */
    while (budget-- && read(STDIN_FILENO, &character, 1) == 1) {
        if (character == '\r')
            continue;
        if (character == '\n') {
            if (discarding) {
                discarding = 0;
                length = 0;
                continue;
            }
            line[length++] = '\n';
            line[length] = 0;
            length = 0;
            return line;
        }
        if (!character || length >= sizeof(line) - 2) {
            discarding = 1;
            length = 0;
        }
        if (!discarding)
            line[length++] = (char)character;
    }
    return NULL;
}
