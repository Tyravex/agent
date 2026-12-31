"""Retain owner XML while reserving the allocated gameplay, HTTP and ASE group."""
import hashlib
import xml.etree.ElementTree as ET


def configure_mta(directory, values, port):
    if not values['SERVER_NAME'].strip():
        raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')

    def update(previous):
        # Reject DTD/entity declarations before parsing untrusted owner XML.
        raw = previous.decode('utf-8-sig', errors='strict')
        if '<!doctype' in raw.lower() or '<!entity' in raw.lower():
            raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
        tree = ET.fromstring(raw)
        if tree.tag != 'config' or tree.attrib:
            raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
        seen = set()
        repeated = {'resource', 'module', 'client_file'}
        for child in tree:
            key = child.tag.casefold()
            if key not in repeated and key in seen:
                raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
            seen.add(key)
        # Only the exact vendor sample is simplified. Owner resource policies
        # are preserved on every subsequent start; no administrator account ships.
        if hashlib.sha256(previous).hexdigest() == 'f9a15b631c2e90b8e7f6945fb3ccce39f6bddeea7785cf5fd8c35dbd23049c00':
            disabled = {'webadmin', 'resourcebrowser', 'resourcemanager', 'performancebrowser', 'ipb', 'admin'}
            for child in list(tree.findall('resource')):
                if child.get('src') in disabled:
                    tree.remove(child)
        managed = dict(servername=values['SERVER_NAME'], serverip='0.0.0.0',
            serverport=port, httpport=str(int(port)+2), httpserver='1',
            maxplayers=values['MAX_PLAYERS'], ase='0' if values['LAN_ONLY']=='true' else '1',
            password=values['SERVER_PASSWORD'], logfile='',
            scriptdebuglogfile='', authfile='')
        for name, value in managed.items():
            for child in list(tree):
                if child.tag.casefold() == name:
                    tree.remove(child)
            ET.SubElement(tree, name).text = value
        return ET.tostring(tree, encoding='utf-8')+b'\n'

    _managed_file(directory, ['mods', 'deathmatch'], 'mtaserver.conf', update)
