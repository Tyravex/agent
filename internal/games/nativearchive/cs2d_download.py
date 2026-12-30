"""Resolve only the official, versioned CS2D asset link; never execute downloaded code."""
import html
import re
from urllib.parse import parse_qs, urljoin, urlsplit

CS2D_CLIENT_URL = 'https://www.unrealsoftware.de/get.php?get=cs2d_1018_linux.zip&p=1'


def cs2d_client_download_url(page, base=CS2D_CLIENT_URL):
    if len(page) > 131072 or base != CS2D_CLIENT_URL:
        raise ValueError('NATIVE_ARTIFACT_METADATA_INVALID')
    for candidate in re.findall(r'href="([^"]+)"', page):
        target = urljoin(base, html.unescape(candidate))
        parsed = urlsplit(target)
        try:
            query = parse_qs(parsed.query, strict_parsing=True)
        except ValueError:
            continue
        if (parsed.scheme == 'https' and parsed.netloc == 'www.unrealsoftware.de'
                and parsed.path == '/get.php' and not parsed.fragment
                and set(query) == {'get', 'p', 'cid'}
                and query['get'] == ['cs2d_1018_linux.zip'] and query['p'] == ['1']
                and len(query['cid']) == 1 and re.fullmatch(r'[0-9]{1,10}', query['cid'][0])):
            return target
    raise ValueError('NATIVE_ARTIFACT_METADATA_INVALID')


def resolve_cs2d_download(artifact, opener):
    if artifact['url'] != CS2D_CLIENT_URL:
        return artifact['url']
    # The website rotates its download-link identifier. It is not an executable installer.
    with opener.open(CS2D_CLIENT_URL, timeout=30) as response:
        if response.status != 200 or response.url != CS2D_CLIENT_URL:
            raise ValueError('NATIVE_ARTIFACT_METADATA_INVALID')
        page = response.read(131073).decode('utf-8', errors='strict')
    return cs2d_client_download_url(page)
