import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import fs from 'node:fs';

const viteHost = process.env.VITE_HOST || '0.0.0.0';
const vitePort = Number.parseInt(process.env.VITE_PORT || '5173', 10);
const apiProxyTarget = process.env.VITE_API_PROXY_TARGET || 'https://127.0.0.1:8910';
const httpsCertFile = process.env.VITE_HTTPS_CERT_FILE || '';
const httpsKeyFile = process.env.VITE_HTTPS_KEY_FILE || '';

// The frontend is HTTPS-only: auth and CSRF cookies are Secure, so a plain
// HTTP server would silently break login. Refuse to start without a cert.
function resolveHttpsOptions() {
  if (!httpsCertFile || !httpsKeyFile) {
    throw new Error(
      'HTTPS is required: set VITE_HTTPS_CERT_FILE and VITE_HTTPS_KEY_FILE ' +
        '(scripts/dev-https.sh generates a self-signed pair).',
    );
  }

  return {
    cert: fs.readFileSync(httpsCertFile),
    key: fs.readFileSync(httpsKeyFile),
  };
}

const securityHeaders = {
  'Strict-Transport-Security': 'max-age=31536000; includeSubDomains',
  'X-Content-Type-Options': 'nosniff',
  'X-Frame-Options': 'DENY',
  'Referrer-Policy': 'strict-origin-when-cross-origin',
  'Permissions-Policy': 'camera=(), microphone=(), geolocation=(), payment=(), usb=()',
};

export default defineConfig(({ command }) => ({
  plugins: [react()],
  server: {
    headers: securityHeaders,
    host: viteHost,
    port: vitePort,
    strictPort: true,
    // `vite build` does not serve anything, so it must not require a cert.
    https: command === 'serve' ? resolveHttpsOptions() : undefined,
    proxy: {
      '/api/v1': {
        target: apiProxyTarget,
        changeOrigin: true,
        ws: true,
        xfwd: true,
        secure: false,
      },
    },
  },
  preview: {
    host: viteHost,
    port: vitePort,
    strictPort: true,
    headers: securityHeaders,
    https: command === 'serve' ? resolveHttpsOptions() : undefined,
  },
  build: {
    outDir: 'dist',
    sourcemap: false,
  },
}));
