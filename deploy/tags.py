"""Select GHCR tags for trusted push events only; never evaluate a ref as shell."""
import os
import re

NUMBER = r'(?:0|[1-9][0-9]*)'
IDENT = rf'(?:{NUMBER}|[0-9A-Za-z-]*[a-zA-Z-][0-9A-Za-z-]*)'
VERSION = re.compile(rf'v{NUMBER}\.{NUMBER}\.{NUMBER}(?:-{IDENT}(?:\.{IDENT})*)?')


def select(ref, sha):
    if ref == 'refs/heads/main' and re.fullmatch('[0-9a-f]{40}', sha):
        return ['edge', 'sha-' + sha[:12]]
    version = ref.removeprefix('refs/tags/')
    if version != ref and len(version) <= 128 and VERSION.fullmatch(version):
        return [version] if '-' in version else [version, 'latest']
    raise ValueError('Expected main or a vX.Y.Z tag with optional prerelease suffix')


if __name__ == '__main__':
    image = 'ghcr.io/' + os.environ['GITHUB_REPOSITORY'].lower()
    tags = select(os.environ['GITHUB_REF'], os.environ['GITHUB_SHA'])
    print('image=' + image)
    print('tags=' + ','.join(f'{image}:{tag}' for tag in tags))
