"""Commit the three independently pinned vendor packages in one private install tree."""
import os


def install_mta_packages(recipe, temporary, staging, download, extract):
    # Identity and digests come only from the compiled recipe, never remote scripts.
    if recipe['id'] != 'multi-theft-auto' or not recipe.get('supportArtifact') or not recipe.get('configurationArtifact'):
        raise ValueError('NATIVE_ARTIFACT_SUPPORT_INVALID')
    configuration = temporary/'configuration.tar.gz'
    download(recipe['configurationArtifact'], configuration)
    config_tree = temporary/'configuration'
    config_tree.mkdir(mode=0o700)
    extract(configuration, config_tree, recipe['configurationArtifact'], 'baseconfig/mtaserver.conf')
    expected = {'acl.xml', 'mtaserver.conf', 'vehiclecolors.conf'}
    files = list((config_tree/'baseconfig').iterdir())
    if {file.name for file in files} != expected or any(not file.is_file() or file.is_symlink() for file in files):
        raise ValueError('NATIVE_ARTIFACT_SUPPORT_INVALID')
    destination = staging/'multitheftauto_linux_x64/mods/deathmatch'
    for file in files:
        target = destination/file.name
        if target.exists() or target.is_symlink():
            raise ValueError('NATIVE_ARCHIVE_DUPLICATE_PATH')
        os.chmod(file, 0o600)
        os.rename(file, target)
    supporting = temporary/'resources.zip'
    download(recipe['supportArtifact'], supporting)
    resources = destination/'resources'
    resources.mkdir(mode=0o700)
    extract(supporting, resources, recipe['supportArtifact'], 'README.md')
    os.chmod(resources/'README.md', 0o644)
