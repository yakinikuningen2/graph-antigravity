import { defineConfig } from 'astro/config';
import node from '@astrojs/node';
import UnoCSS from '@unocss/astro';

export default defineConfig({
  output: 'server',
  adapter: node({
    mode: 'standalone',
  }),
  integrations: [
    UnoCSS({
      injectReset: true,
    }),
  ],
  server: {
    host: true,
    port: 4321,
  },
});
