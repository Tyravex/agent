"""Preserve Unreal array directives while replacing only compiled scalar fields."""
import re


def _managed_unreal_ini(base, components, filename, resolve, seed=b""):
    def transform(raw):
        if not raw:
            raw = seed
        text = raw.decode("utf-8-sig")
        if any(ord(c) < 32 and c not in "\r\n\t" for c in text) or "\x7f" in text:
            raise ValueError("STEAM_GAME_CONFIGURATION_INVALID")
        rows, values, names = [], {}, {}
        section = None
        for line in text.splitlines():
            stripped = line.strip()
            match = re.fullmatch(r"\[([^\[\]]+)\]", stripped)
            if match:
                section = match.group(1).casefold()
                if section in names:
                    raise ValueError("STEAM_GAME_CONFIGURATION_INVALID")
                names[section] = match.group(1)
                values[section] = []
                rows.append((section, None, line))
                continue
            if stripped.startswith("["):
                raise ValueError("STEAM_GAME_CONFIGURATION_INVALID")
            pair = None
            if stripped and not stripped.startswith((";", "#")) and "=" in stripped:
                key, value = stripped.split("=", 1)
                pair = (key.strip(), value.strip())
                values.setdefault(section, []).append(pair)
            rows.append((section, pair, line))
        managed = resolve(values)
        canonical = {name.casefold(): name for name in managed}
        fields = {name.casefold(): {key.casefold(): key for key in fields} for name, fields in managed.items()}
        owner_sections = {key: name for name, keys in fields.items() for key in keys}
        output, seen = [], set()
        current = None
        def finish():
            if current in canonical:
                output.extend(key + "=" + value for key, value in managed[canonical[current]].items())
        for section, pair, line in rows:
            if pair is None and line.strip().startswith("["):
                finish()
                current = section
                output.append(line)
                continue
            if current in canonical and not line.strip():
                continue
            if pair is not None:
                key = pair[0].casefold()
                plain = key.lstrip("+-.!")
                if plain in owner_sections:
                    if key != plain or current != owner_sections[plain] or (current, key) in seen:
                        raise ValueError("STEAM_GAME_CONFIGURATION_INVALID")
                    seen.add((current, key))
                    continue
            output.append(line)
        finish()
        for name, replacements in managed.items():
            if name.casefold() not in names:
                output.append("[" + name + "]")
                output.extend(key + "=" + value for key, value in replacements.items())
        return ("\n".join(output).rstrip() + "\n").encode()
    _managed_file(base, components, filename, transform)
