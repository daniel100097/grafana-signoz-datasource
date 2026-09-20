import { readFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { defineConfig, type Plugin } from 'vite';

const root = import.meta.dirname;
const assets = [
  ['src/plugin.json', 'plugin.json'],
  ['src/img/logo.svg', 'img/logo.svg'],
  ['README.md', 'README.md'],
  ['LICENSE', 'LICENSE'],
  ['docs/queries.md', 'docs/queries.md'],
  ['docs/architecture.md', 'docs/architecture.md'],
  ['provisioning/dashboards/signoz-overview.json', 'dashboards/overview.json'],
] as const;

function grafanaAssets(): Plugin {
  return {
    name: 'grafana-plugin-assets',
    async buildStart() {
      const packagePath = resolve(root, 'package.json');
      this.addWatchFile(packagePath);
      const metadata: unknown = JSON.parse(await readFile(packagePath, 'utf8'));
      if (
        typeof metadata !== 'object' ||
        metadata === null ||
        !('version' in metadata) ||
        typeof metadata.version !== 'string'
      ) {
        throw new Error('package.json must include a string version');
      }
      const { version } = metadata;
      await Promise.all(
        assets.map(async ([sourcePath, fileName]) => {
          const path = resolve(root, sourcePath);
          this.addWatchFile(path);
          const content = await readFile(path);
          this.emitFile({
            type: 'asset',
            fileName,
            source:
              fileName === 'plugin.json'
                ? content
                    .toString()
                    .replaceAll('%VERSION%', version)
                    .replaceAll('%TODAY%', new Date().toISOString().slice(0, 10))
                : content,
          });
        })
      );
    },
  };
}

export default defineConfig(({ mode }) => ({
  plugins: [grafanaAssets()],
  publicDir: false,
  esbuild: { jsx: 'automatic' },
  build: {
    target: 'es2022',
    outDir: 'dist',
    // Frontend builds must preserve the Go executables in the same directory.
    emptyOutDir: false,
    sourcemap: true,
    minify: mode === 'development' ? false : 'esbuild',
    modulePreload: false,
    rollupOptions: {
      input: resolve(root, 'src/module.ts'),
      preserveEntrySignatures: 'strict',
      external: ['react', 'react-dom', 'react/jsx-runtime', '@grafana/data', '@grafana/runtime', '@grafana/ui', 'rxjs'],
      output: {
        // Grafana's plugin loader expects an AMD module with shared runtime dependencies.
        format: 'amd',
        entryFileNames: 'module.js',
        inlineDynamicImports: true,
        exports: 'named',
      },
    },
  },
}));
