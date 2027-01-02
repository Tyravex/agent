"""Preserve owner race options while restoring allocation-owned settings."""
import re
import xml.etree.ElementTree as ET

CONFIG_LIMIT = 128 * 1024
CONFIG_ERROR = "NATIVE_SUPERTUXKART_CONFIGURATION_INVALID"
SUPPORTED_MODES = {"3", "4", "6", "7", "8"}


def _xml(raw, root_name, version=None):
    if not isinstance(raw, bytes) or len(raw) > CONFIG_LIMIT:
        raise ValueError(CONFIG_ERROR)
    if not raw:
        attributes = {} if version is None else {"version": version}
        return ET.Element(root_name, attributes)
    try:
        text = raw.decode("utf-8-sig", errors="strict")
        # Do not let owner XML resolve entities or introduce a different encoding.
        if re.search(r"<!\s*(?:DOCTYPE|ENTITY)\b", text, re.I):
            raise ValueError(CONFIG_ERROR)
        declaration = re.match(r"\s*<\?xml\s+([^?]+)\?>", text)
        if declaration:
            encoding = re.search(r"encoding\s*=\s*['\"]([^'\"]+)", declaration[1], re.I)
            if encoding and encoding[1].lower() not in ("utf-8", "utf8"):
                raise ValueError(CONFIG_ERROR)
        parser = ET.XMLParser(target=ET.TreeBuilder(insert_comments=True))
        root = ET.fromstring(text, parser=parser)
    except (UnicodeError, ET.ParseError) as error:
        raise ValueError(CONFIG_ERROR) from error
    if root.tag != root_name or (version is not None and root.attrib != {"version": version}):
        raise ValueError(CONFIG_ERROR)
    count = 0
    pending = [(root, 0)]
    while pending:
        node, depth = pending.pop()
        count += 1
        if depth > 16 or count > 2048:
            raise ValueError(CONFIG_ERROR)
        if isinstance(node.tag, str) and ("{" in node.tag or ":" in node.tag):
            raise ValueError(CONFIG_ERROR)
        pending.extend((child, depth + 1) for child in node)
    names = [child.tag for child in root if isinstance(child.tag, str)]
    if len(names) != len(set(names)):
        raise ValueError(CONFIG_ERROR)
    return root


def _save(root):
    result = ET.tostring(root, encoding="utf-8", xml_declaration=True) + b"\n"
    if len(result) > CONFIG_LIMIT:
        raise ValueError(CONFIG_ERROR)
    return result


def allocation_ports(port):
    """The second assigned UDP port is discovery, never a free/random substitute."""
    if not isinstance(port, str) or re.fullmatch(r"[0-9]{4,5}", port) is None:
        raise ValueError(CONFIG_ERROR)
    primary = int(port)
    if str(primary) != port or not 1024 <= primary <= 65534:
        raise ValueError(CONFIG_ERROR)
    client = primary + 2 if primary <= 65533 else primary - 1
    return {"server-port": str(primary), "server-discovery-port": str(primary + 1), "client-port": str(client)}


def transform_engine_config(trusted_template, port):
    """Copy trusted physics settings and replace only the assigned network ports."""
    root = _xml(trusted_template, "config")
    nodes = root.findall("network-ports")
    if len(nodes) != 1 or len(nodes[0]) or set(nodes[0].attrib) != {"server-port", "server-discovery-port", "client-port"}:
        raise ValueError(CONFIG_ERROR)
    nodes[0].attrib.update(allocation_ports(port))
    return _save(root)


def transform_server_config(previous, values, port):
    """Keep owner race options; restore panel-owned identity, capacity and ports."""
    allocation_ports(port)
    name = values.get("SERVER_NAME", "")
    password = values.get("JOIN_PASSWORD", "")
    maximum = values.get("MAX_PLAYERS", "8")
    mode = values.get("GAME_MODE", "3")
    difficulty = values.get("DIFFICULTY", "0")
    if (re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}", name) is None
            or re.fullmatch(r"[0-9]{1,2}", maximum) is None or not 1 <= int(maximum) <= 20
            or str(int(maximum)) != maximum or mode not in SUPPORTED_MODES
            or difficulty not in ("0", "1", "2", "3")
            or (password and re.fullmatch(r"[A-Za-z0-9._~+/-]{12,64}", password) is None)):
        raise ValueError(CONFIG_ERROR)
    root = _xml(previous, "server-config", "6")
    managed = {"server-name": name, "server-port": port, "server-max-players": maximum,
               "server-mode": mode, "server-difficulty": difficulty,
               "enable-console": "true", "wan-server": "false", "firewalled-server": "false",
               "private-server-password": password, "ipv6-connection": "false", "ranked": "false"}
    for key, value in managed.items():
        node = root.find(key)
        if node is None:
            node = ET.SubElement(root, key)
        elif len(node) or set(node.attrib) != {"value"} or (node.text or "").strip():
            raise ValueError(CONFIG_ERROR)
        node.set("value", value)
    # Keep upstream validation enabled. Direct mode is an official server mode;
    # never weaken the account validation setting used by advertised WAN servers.
    validation = root.find("validating-player")
    if validation is None:
        validation = ET.SubElement(root, "validating-player")
    validation.attrib.clear()
    validation.set("value", "true")
    return _save(root)


def transform_private_user_config(previous):
    """Do not import extra engine arguments or random-port preferences from state."""
    root = _xml(previous, "stkconfig")
    root.set("version", "8")
    command = root.find("commandline")
    if command is None:
        command = ET.SubElement(root, "commandline")
    if len(command):
        raise ValueError(CONFIG_ERROR)
    command.attrib.clear()
    command.set("value", "")
    network = root.find("Network")
    if network is None:
        network = ET.SubElement(root, "Network")
    # Missing boolean attributes are reported as invalid by the upstream parser.
    # Seed only its documented defaults; retain previously generated preferences.
    for key, value in {"enable-network-splitscreen": "false", "log-network-packets": "false",
                       "random-client-port": "true", "lobby-chat": "true", "race-chat": "true",
                       "lan-server-gp": "false", "wan-server-gp": "true"}.items():
        if key not in network.attrib:
            network.set(key, value)
    network.set("random-server-port", "false")
    network.set("default-ip-type", "1")
    network.set("ipv6-lan", "false")
    return _save(root)
