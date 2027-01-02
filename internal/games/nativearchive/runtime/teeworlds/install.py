"""Install the fixed headless runtime marker, retaining recognized owner data."""
from pathlib import Path
import json
import os
import stat
import sys
import tempfile

SOURCE_COMMIT = '4fc25a17fef3e6c2bf4d52b0421e0d69ecaa1e79'
SOURCE_SHA = '585f5888faad7f38290008e5ce487f970787b94ac417afa39f1de5ae9ffcddb9'
MARKER = '.tyravex-teeworlds.json'
IDENTITY = {'format': 1, 'sourceCommit': SOURCE_COMMIT, 'sourceSha256': SOURCE_SHA}
PLACEHOLDER = b'# The agent selects the reviewed, root-owned Teeworlds runtime.\n'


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


def install(recipe, root=Path('/app'), runtime=Path('/opt/tyravex/teeworlds')):
    if (recipe['id'] != 'teeworlds' or recipe['eggKey'] != 'tyravex.teeworlds.server'
            or recipe['binary'] != 'bin/teeworlds_srv' or recipe['artifact']['sha256'] != SOURCE_SHA
            or recipe['artifact']['format'] != 'zip'):
        raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
    engine = json.loads(read_regular(runtime / '.tyravex-identity.json', 1024 * 1024))
    if (engine['sourceCommit'] != SOURCE_COMMIT or engine['mapsCommit'] != '1d3401a37a3334e311faf18a22aeff0e0ac9ee65'
            or engine['noAudioPayload'] is not True or engine['package'] != recipe['artifact']):
        raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
    if read_regular(runtime / 'teeworlds_srv', 32 * 1024 * 1024)[:4] != b'\x7fELF':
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
        _managed_file(root, ['project', 'bin'], 'teeworlds_srv', lambda _old: PLACEHOLDER)
        _managed_file(root, ['project'], MARKER, lambda _old: marker)
    else:
        with tempfile.TemporaryDirectory(prefix='.teeworlds-install-', dir=root) as temporary:
            target = Path(temporary) / 'project'
            target.mkdir(mode=0o700)
            (target / 'bin').mkdir(mode=0o700)
            (target / 'bin/teeworlds_srv').write_bytes(PLACEHOLDER)
            (target / MARKER).write_bytes(marker)
            (target / 'README-TYRAVEX.txt').write_text(
                'Teeworlds 0.7.5 Linux dedicated server. The panel owns its UDP allocation. '
                'Edit ordinary scalar preferences in server.cfg while stopped; managed name, slots, '
                'map, joining password and port are restored on start. Only documented gameplay '
                'preferences are applied; arbitrary owner command scripts are not executed. '
                'The application console uses a private loopback channel. shutdown stops normally; '
                'Kill may lose state. Back up the entire stopped volume. Recognized reinstalls '
                'retain owner files. The immutable engine retains original source/notices and two '
                'reviewed maps; no client or audio payload is installed. Multiplayer joining and '
                'capacity require separate deployment tests.\n',encoding='utf-8')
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
