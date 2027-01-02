"""Install the fixed headless runtime marker, retaining recognized owner data."""
from pathlib import Path
import json
import hashlib
import os
import stat
import sys
import tempfile

SOURCE_COMMIT = '7e1ecdc04dcdd117112d2cb2b89fbba69e72d9b2'
SOURCE_SHA = '37a9ba0349ec7f300449c18aa277e9747bd8c580c1567d79b50058a07fcacc70'
ARTIFACT = {'url': 'https://raw.githubusercontent.com/Davwyn/TachyonsCE/7e1ecdc04dcdd117112d2cb2b89fbba69e72d9b2/server/TachyonsCEServer.jar', 'bytes': 677280, 'sha256': '37a9ba0349ec7f300449c18aa277e9747bd8c580c1567d79b50058a07fcacc70', 'format': 'jar', 'mainClass': 'tk.spgames.spaceteamserver.Main', 'maxEntries': 598, 'maxUnpackedBytes': 1292955}
MARKER = '.tyravex-tachyon.json'
IDENTITY = {'format': 1, 'sourceCommit': SOURCE_COMMIT, 'sourceSha256': SOURCE_SHA}
PLACEHOLDER = b'# The agent selects the reviewed, root-owned Tachyons CE runtime.\n'


def read_regular(path, maximum):
    descriptor = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    with os.fdopen(descriptor, 'rb') as stream:
        info = os.fstat(stream.fileno())
        if not stat.S_ISREG(info.st_mode) or info.st_nlink != 1 or info.st_size > maximum:
            raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
        data = stream.read(maximum + 1)
    if len(data) > maximum:
        raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
    return data


def install(recipe, root=Path('/app'), runtime=Path('/opt/tyravex/tachyon')):
    if (recipe['id'] != 'tachyon' or recipe['eggKey'] != 'tyravex.tachyon.server'
            or recipe['binary'] != 'bin/TachyonsCEServer.jar' or recipe['artifact']['sha256'] != SOURCE_SHA
            or recipe['artifact']['format'] != 'jar' or recipe['artifact'] != ARTIFACT):
        raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
    engine = json.loads(read_regular(runtime / '.tyravex-identity.json', 1024 * 1024))
    if (engine['sourceCommit'] != SOURCE_COMMIT
            or engine['noAudioPayload'] is not True):
        raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
    if hashlib.sha256(read_regular(runtime / 'server.jar', 1024 * 1024)).hexdigest() != SOURCE_SHA:
        raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
    # Keep common filesystem anchoring in one compiled-in module shared by runtimes.
    sys.path.insert(0, str(runtime / 'control'))
    from bounded_file import _managed_file
    if not stat.S_ISDIR(root.lstat().st_mode):
        raise ValueError('NATIVE_ARCHIVE_EXISTING_PROJECT')
    project = root / 'project'
    os.umask(0o077)
    marker = (json.dumps(IDENTITY, sort_keys=True) + '\n').encode()
    if project.is_symlink():
        raise ValueError('NATIVE_ARCHIVE_EXISTING_PROJECT')
    if project.exists() and (not project.is_dir() or any(project.iterdir())):
        try:
            previous = json.loads(read_regular(project / MARKER, 1024))
        except (OSError, ValueError, UnicodeError) as error:
            raise ValueError('NATIVE_ARCHIVE_EXISTING_PROJECT') from error
        if previous != IDENTITY:
            raise ValueError('NATIVE_ARCHIVE_EXISTING_PROJECT')
        # A reinstall refreshes only fixed launcher metadata, never owner config or saves.
        _managed_file(root, ['project', 'bin'], 'TachyonsCEServer.jar', lambda _old: PLACEHOLDER)
        _managed_file(root, ['project'], MARKER, lambda _old: marker)
    else:
        with tempfile.TemporaryDirectory(prefix='.tachyon-install-', dir=root) as temporary:
            target = Path(temporary) / 'project'
            target.mkdir(mode=0o700)
            (target / 'bin').mkdir(mode=0o700)
            (target / 'bin/TachyonsCEServer.jar').write_bytes(PLACEHOLDER)
            (target / MARKER).write_bytes(marker)
            (target / 'README-TYRAVEX.txt').write_text(
                'Tachyons CE 1.0.2 / server a0.8.21-CE.1.0.2 on maintained Java 21. '
                'Use the matching upstream client. The panel restores the shared TCP/UDP '
                'port and disables remote reset. Application commands use a private PTY, '
                'not a shell. Stop and /exit save normally through the fixed adapter. '
                'Ordinary preferences are edited in config.cfg while stopped; saves '
                'live in DataBase. World generation, models and the actual JAR remain '
                'immutable outside the owner project. Upstream optional Singularity '
                'layout SINGU is missing; its sample event remains disabled. No client '
                'or audio payload is installed. Back up the entire stopped service '
                'volume. Recognized reinstall retains owner files. External joining '
                'and multiplayer capacity require separate verification.\n',encoding='utf-8')
            if project.is_symlink() or project.exists() and (not project.is_dir() or any(project.iterdir())):
                raise ValueError('NATIVE_ARCHIVE_EXISTING_PROJECT')
            os.rename(target, project)
    print('NATIVE_ARCHIVE_INSTALL_COMPLETE', flush=True)


if __name__ == '__main__':
    try:
        install(json.loads(sys.argv[1]))
    except Exception:
        print('NATIVE_ARCHIVE_INSTALL_FAILED', file=sys.stderr)
        raise SystemExit(1)
