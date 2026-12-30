"""Keep owner resources while forcing reviewed GTA Connected networking and game fields."""
import re
import xml.etree.ElementTree as ET


def configure_gtac(base, directory, values, port):
    def update(previous):
        raw=previous.decode('utf-8-sig',errors='strict')
        # No DTD or entity expansion is needed for an owner's small server configuration.
        if re.search(r'<!\s*(?:DOCTYPE|ENTITY)',raw,re.IGNORECASE):
            raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
        parser=ET.XMLParser(target=ET.TreeBuilder(insert_comments=True))
        root=ET.fromstring(raw,parser=parser)
        if root.tag!='server':raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
        managed={'servername':values['SERVER_NAME'],'game':values['GAME_TYPE'],
                 'maxplayers':values['MAX_PLAYERS'],'serverbrowser':'false' if values['LAN_ONLY']=='true' else 'true',
                 'port':port,'httpport':port,'bindip':'0.0.0.0','httpserver':'true','rcon':'false'}
        for key,value in managed.items():
            nodes=root.findall(key)
            if len(nodes)>1:raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
            node=nodes[0] if nodes else ET.SubElement(root,key)
            node.text=value
        ET.indent(root)
        return ET.tostring(root,encoding='utf-8',xml_declaration=True)+b'\n'
    _managed_file(directory,[],'server.xml',update)
