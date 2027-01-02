"""Install the fixed headless runtime marker, retaining recognized owner data."""
from pathlib import Path
import json
import os
import stat
import sys
import tempfile

SOURCE_COMMIT = '1fb491f507216c5d181ccd85f29ff08eca003827'
SOURCE_SHA = '370270c7dcbecbc46b0e8fe8796ba5a64f63e4a54f1a20bca4bffd640293a596'
MARKER = '.tyravex-supertuxkart.json'
IDENTITY = {'format': 1, 'sourceCommit': SOURCE_COMMIT, 'sourceSha256': SOURCE_SHA}
PLACEHOLDER = b'# The agent selects the reviewed, root-owned SuperTuxKart runtime.\n'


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


def install(recipe, root=Path('/app'), runtime=Path('/opt/tyravex/supertuxkart')):
    if (recipe['id'] != 'supertuxkart' or recipe['eggKey'] != 'tyravex.supertuxkart.server'
            or recipe['binary'] != 'bin/supertuxkart' or recipe['artifact']['sha256'] != SOURCE_SHA
            or recipe['artifact']['format'] != 'tar.gz'):
        raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
    engine = json.loads(read_regular(runtime / '.tyravex-identity.json', 1024 * 1024))
    if (engine['sourceCommit'] != SOURCE_COMMIT or engine['sourceArchive']['sha256'] != SOURCE_SHA
            or engine['assetRevision'] != 18614 or engine['noAudioPayload'] is not True
            or engine['assetPackage'] != recipe.get('supportArtifact')):
        raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
    if read_regular(runtime / 'supertuxkart', 32 * 1024 * 1024)[:4] != b'\x7fELF':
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
        _managed_file(root, ['project', 'bin'], 'supertuxkart', lambda _old: PLACEHOLDER)
        _managed_file(root, ['project'], MARKER, lambda _old: marker)
    else:
        with tempfile.TemporaryDirectory(prefix='.supertuxkart-install-', dir=root) as temporary:
            target = Path(temporary) / 'project'
            target.mkdir(mode=0o700)
            (target / 'bin').mkdir(mode=0o700)
            (target / 'bin/supertuxkart').write_bytes(PLACEHOLDER)
            (target / MARKER).write_bytes(marker)
            (target / 'README-TYRAVEX.txt').write_text(
                'Headless SuperTuxKart 1.5 direct-IP server. The panel owns its paired UDP allocation. '
                'Edit server_config.xml while stopped; managed ports, name and capacity are restored on start. '
                'Recognized reinstalls retain owner configuration and files. Console quit stops normally; '
                'Kill may lose state. Back up the entire stopped volume. The runtime retains original '
                'source and notices and contains no music. Player joining and capacity need separate deployment tests.\n',
                encoding='utf-8')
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
