"""Install the fixed headless runtime marker, retaining recognized owner data."""
from pathlib import Path
import json
import os
import stat
import sys
import tempfile

SOURCE_COMMIT = '564d1467f63183aecb90c935233eda071916b846'
SOURCE_SHA = '02316d6f02ac2ac501aa4df3940780c8f841ba744f51b2e529dc0445d56aaa1e'
MARKER = '.tyravex-ragecoop.json'
IDENTITY = {'format': 1, 'sourceCommit': SOURCE_COMMIT, 'sourceSha256': SOURCE_SHA}
PLACEHOLDER = b'# The agent selects the reviewed, root-owned RAGECOOP runtime.\n'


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


def install(recipe, root=Path('/app'), runtime=Path('/opt/tyravex/ragecoop')):
    if (recipe['id'] != 'ragecoop' or recipe['eggKey'] != 'tyravex.ragecoop.server'
            or recipe['binary'] != 'bin/RageCoop.Server.dll' or recipe['artifact']['sha256'] != SOURCE_SHA
            or recipe['artifact']['format'] != 'zip'):
        raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
    engine = json.loads(read_regular(runtime / '.tyravex-identity.json', 1024 * 1024))
    if (engine['sourceCommit'] != SOURCE_COMMIT
            or engine['noAudioPayload'] is not True or engine['package'] != recipe['artifact']):
        raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
    if read_regular(runtime / 'RageCoop.Server.dll', 32 * 1024 * 1024)[:2] != b'MZ':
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
        _managed_file(root, ['project', 'bin'], 'RageCoop.Server.dll', lambda _old: PLACEHOLDER)
        _managed_file(root, ['project'], MARKER, lambda _old: marker)
    else:
        with tempfile.TemporaryDirectory(prefix='.ragecoop-install-', dir=root) as temporary:
            target = Path(temporary) / 'project'
            target.mkdir(mode=0o700)
            (target / 'bin').mkdir(mode=0o700)
            (target / 'bin/RageCoop.Server.dll').write_bytes(PLACEHOLDER)
            (target / MARKER).write_bytes(marker)
            (target / 'README-TYRAVEX.txt').write_text(
                'RAGECOOP Linux amd64 source build on maintained .NET 10. The upstream tag '
                '1.5.4.7 source embeds server assembly version 1.5.4.5 / protocol 1.5.4. '
                'Use a matching compatible GTA V RAGECOOP client. The panel owns the UDP '
                'allocation, server name, slots and greeting. Edit bounded gameplay scalars '
                'in Settings.xml while stopped; managed values are restored on start. '
                'This initial profile is stock FreeRoam, unlisted and direct-IP. Owner resource '
                'DLLs and client downloads are not loaded. Automatic upstream updates, master '
                'registration, voice, P2P and ZeroTier remain off. Console input is application '
                'chat/commands, never a shell; shutdown stops normally. Back up the entire '
                'stopped service volume. Recognized reinstalls retain owner files. Native '
                'lifecycle tests do not certify external joining, routing or capacity.\n',encoding='utf-8')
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
