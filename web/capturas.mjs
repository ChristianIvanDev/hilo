// Uso: node capturas.mjs <carpeta>   Con la página servida en el puerto 4358.
import { chromium } from '@playwright/test';

const carpeta = process.argv[2] ?? '../docs';
const url = process.env.HILO_SITIO ?? 'http://127.0.0.1:4358/';
const navegador = await chromium.launch({ channel: 'chrome' });
const fotos = [
  ['reintentos', { width: 1360, height: 1000 }, 'light', 'reintentos', true],
  ['pregunta', { width: 1360, height: 1000 }, 'light', 'consulta-lenta', false],
  ['oscuro', { width: 1360, height: 1000 }, 'dark', 'una-por-una', true],
  ['roto', { width: 1360, height: 1000 }, 'light', 'hilo-roto', true],
  ['telefono', { width: 390, height: 844 }, 'light', 'aviso-perdido', true],
];
await Promise.all(fotos.map(async ([nombre, viewport, colorScheme, caso, resuelto]) => {
  const page = await navegador.newPage({ viewport, colorScheme, reducedMotion: 'reduce' });
  await page.goto(`${url}#${caso}`);
  await page.getByRole('checkbox').check();
  await page.getByRole('button', { name: 'Acepto y continúo' }).click();
  await page.locator('#vista .cascada').waitFor();
  if (resuelto) await page.getByRole('button', { name: 'No sé, dime' }).click();
  await page.evaluate(() => scrollTo(0, 0));
  await page.screenshot({ path: `${carpeta}/${nombre}.png`, fullPage: true });
}));
await navegador.close();
