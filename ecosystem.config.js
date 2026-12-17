module.exports = {
  apps: [
    {
      name: 'waha-go',
      script: './waha',
      cwd: __dirname,
      autorestart: true,
      watch: false,
      max_memory_restart: '300M',
      env: {
        WHATSAPP_API_PORT: '3000',
        WHATSAPP_API_HOSTNAME: '0.0.0.0',
        WAHA_BASE_URL: 'http://localhost:3000',
        WAHA_DASHBOARD_ENABLED: 'true',
        WAHA_DASHBOARD_USERNAME: 'waha',
        WAHA_DASHBOARD_PASSWORD: 'waha',
        WHATSAPP_START_SESSION: 'default',
        WAHA_PRINT_QR: 'true'
      }
    }
    // Uncomment below if you also want Cloudflare Tunnel via PM2 (e.g. Termux / VPS):
    // ,{
    //   name: 'cf-tunnel',
    //   script: 'cloudflared',
    //   args: 'tunnel --url http://localhost:3000',
    //   autorestart: true
    // }
  ]
};
