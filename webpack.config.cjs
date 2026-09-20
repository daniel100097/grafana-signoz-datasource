const path = require('path');
const CopyPlugin = require('copy-webpack-plugin');

module.exports = {
  entry: './src/module.ts',
  output: {
    filename: 'module.js',
    path: path.resolve(__dirname, 'dist'),
    library: { type: 'amd' },
    publicPath: 'auto',
  },
  externals: ['react', 'react-dom', 'react/jsx-runtime', '@grafana/data', '@grafana/runtime', '@grafana/ui', 'rxjs'],
  module: {
    rules: [
      {
        test: /\.tsx?$/,
        exclude: /node_modules/,
        use: {
          loader: 'ts-loader',
          options: { transpileOnly: true, compilerOptions: { noEmit: false } },
        },
      },
    ],
  },
  resolve: { extensions: ['.ts', '.tsx', '.js'] },
  plugins: [
    new CopyPlugin({
      patterns: [
        {
          from: 'src/plugin.json',
          transform: (content) =>
            Buffer.from(
              content
                .toString()
                .replace(/%VERSION%/g, require('./package.json').version)
                .replace(/%TODAY%/g, new Date().toISOString().slice(0, 10))
            ),
        },
        { from: 'src/img', to: 'img' },
        { from: 'README.md' },
        { from: 'docs/queries.md', to: 'docs/queries.md' },
        { from: 'docs/architecture.md', to: 'docs/architecture.md' },
        { from: 'LICENSE' },
        {
          from: 'provisioning/dashboards/signoz-overview.json',
          to: 'dashboards/overview.json',
        },
      ],
    }),
  ],
  devtool: 'source-map',
};
