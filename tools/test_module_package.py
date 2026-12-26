"""Regression cases for Companion 5.1.3's streaming manifest lookup."""
import io
import tarfile
import unittest

from validate_module_package import inspect_package


class ModuleLayoutTests(unittest.TestCase):
    def reject(self, names, message):
        stream = io.BytesIO()
        with tarfile.open(fileobj=stream, mode='w:gz') as archive:
            for name in names:
                entry = tarfile.TarInfo(name)
                if name.endswith('/'):
                    entry.type = tarfile.DIRTYPE
                archive.addfile(entry)
        with self.assertRaisesRegex(ValueError, message):
            inspect_package(stream.getvalue(), '0.1.5')

    def test_importer_requires_prefix_before_manifest(self):
        manifest = 'pkg/companion/manifest.json'
        self.reject([manifest], 'missing manifest')
        self.reject([manifest, 'pkg/', 'pkg/companion/'], 'missing manifest')
        self.reject(['pkg/companion/', 'pkg/', manifest], 'missing manifest')

    def test_explicit_directories(self):
        manifest = 'pkg/companion/manifest.json'
        self.reject(['pkg/', manifest], 'explicit')
        self.reject(['pkg/main.js', 'pkg/', 'pkg/companion/', manifest], 'First entry')


if __name__ == '__main__':
    unittest.main()
