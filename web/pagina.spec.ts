import { readFileSync } from 'node:fs';
import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';

const entrar = async (page: Page, ruta = '') => {
  await page.goto(`./${ruta}`);
  await page.getByRole('checkbox').check();
  await page.getByRole('button', { name: 'Acepto y continúo' }).click();
  await expect(page.locator('#vista .cascada')).toBeVisible();
};

test.beforeEach(({ page }) => {
  page.on('pageerror', (e) => { throw e; });
  page.on('console', (m) => { if (m.type() === 'error') throw new Error(m.text()); });
});

test('el descargo no se puede saltar', async ({ page }) => {
  await page.goto('./');
  const aceptar = page.getByRole('button', { name: 'Acepto y continúo' });
  await expect(aceptar).toBeDisabled();
  for (let i = 0; i < 3; i++) await page.keyboard.press('Escape');
  await expect(aceptar).toBeVisible();
  await page.getByRole('checkbox').check();
  await aceptar.click();
  await page.reload();
  await expect(page.locator('#vista .cascada')).toBeVisible();
  await expect(page.getByRole('dialog')).toBeHidden();
  await page.getByRole('button', { name: 'Descargo de responsabilidad' }).click();
  await expect(page.getByText(/Lo aceptaste el \d{4}-\d\d-\d\d/)).toBeVisible();
});

// caso, renglón culpable, veredicto
const CULPABLES: [string, string, string, string][] = [
  ['consulta-lenta', 'inventario', 'SELECT movimientos', 'El tiempo se fue en inventario'],
  ['una-por-una', 'tienda', 'GET /existencias/{articulo}', 'Tienda hizo 60 veces lo mismo'],
  ['reintentos', 'pagos', 'POST /cargos', 'Banco falló y pagos insistió'],
  ['pocos-lugares', 'tienda', 'POST /cobros', 'Pagos no alcanzaba a atender'],
  ['banco-caido', 'banco', 'autorizar cargo', 'El error nació en banco'],
  ['aviso-perdido', 'avisos', 'mandar correo', 'Algo falló en avisos y nadie se enteró'],
  ['hilo-roto', 'tienda', 'POST /cobros', 'El hilo se corta entre tienda y pagos'],
];

test('se resuelven las siete', async ({ page }) => {
  await entrar(page);
  for (const [i, [, servicio, nombre, titulo]] of CULPABLES.entries()) {
    await page.locator(`button.renglon[data-servicio="${servicio}"][data-nombre="${nombre}"]`).first().click();
    await expect(page.locator('.veredicto')).toContainText('Acertaste');
    await expect(page.locator('.veredicto h3')).toHaveText(titulo);
    await expect(page.locator('.veredicto')).toBeFocused();
    await expect(page.locator('.culpable').first()).toContainText('Aquí');
    await expect(page.locator('.tela svg')).toBeVisible();
    if (i < 6) await page.getByRole('button', { name: 'Siguiente compra' }).click();
  }
  await expect(page.getByText('Resolviste las siete. Acertaste 7.')).toBeVisible();
});

test('distingue casi, no y no sé', async ({ page }) => {
  await entrar(page, '#banco-caido');
  await page.locator('button.renglon[data-servicio="banco"]').first().click();
  await expect(page.locator('.veredicto')).toContainText('Casi');
  await page.getByRole('button', { name: 'Intentar otra vez' }).click();
  await page.locator('button.renglon[data-servicio="inventario"]').first().click();
  await expect(page.locator('.veredicto')).toContainText('No era ese');
  await expect(page.locator('.elegida')).toContainText('Tu respuesta');
  await page.getByRole('button', { name: 'Intentar otra vez' }).click();
  await page.getByRole('button', { name: 'No sé, dime' }).click();
  await expect(page.locator('.veredicto')).toContainText('El error nació en banco');
});

test('la normal no culpa a nadie y sesenta iguales caben en un renglón', async ({ page }) => {
  await entrar(page, '#sanas');
  await expect(page.locator('.culpable')).toHaveCount(0);
  await page.getByRole('button', { name: /La de sesenta artículos/ }).click();
  await expect(page.locator('.renglon', { hasText: '× 60' })).toHaveCount(3);
});

test('abre archivos propios y explica los que no sirven', async ({ page }) => {
  await entrar(page);
  const abrir = (name: string, texto: string) => page.locator('#archivo').setInputFiles({ name, mimeType: 'application/json', buffer: Buffer.from(texto) });
  await abrir('x.json', 'hola');
  await expect(page.getByRole('alert')).toContainText('no es un JSON de trazas válido');
  await abrir('x.json', '{}');
  await expect(page.getByRole('alert')).toContainText('no hay ninguna traza');
  const sanas = readFileSync('public/casos/sanas.json', 'utf8');
  await abrir('x.jsonl', sanas + readFileSync('public/casos/reintentos.json', 'utf8'));
  await expect(page.locator('#propias [role=status]')).toHaveText('21 trazas, 1 con algo que revisar.');
  await expect(page.locator('#propias .veredicto h3')).toHaveText('Banco falló y pagos insistió');
  await page.locator('#propias .trazas button').nth(3).click();
  await expect(page.locator('#propias')).toContainText('No encontré nada raro en esta.');
  const tramo = (n: string) => `{"traceId":"ab","spanId":"0${n.length}","name":"${n}","startTimeUnixNano":"1000000000000000000","endTimeUnixNano":"1000000900000000000"}`;
  await abrir('malo.json', `{"resourceSpans":[{"scopeSpans":[{"spans":[${tramo('<img src=x onerror=alert(1)>')}]}]}]}`);
  await expect(page.locator('#propias .trazas')).toContainText('<img src=x');
  await expect(page.locator('#propias img')).toHaveCount(0);
});

test('nada sale a otro sitio', async ({ page, baseURL }) => {
  const fuera: string[] = [];
  page.on('request', (r) => { if (!r.url().startsWith(new URL(baseURL!).origin)) fuera.push(r.url()); });
  await entrar(page);
  await page.getByRole('button', { name: 'No sé, dime' }).click();
  expect(fuera).toEqual([]);
});

for (const tema of ['light', 'dark'] as const) {
  test(`accesible y sin desbordes, tema ${tema}`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: tema, reducedMotion: 'reduce' });
    await page.goto('./');
    const revisar = async () => expect((await new AxeBuilder({ page }).analyze()).violations.map((v) => [v.id, v.nodes.map((n) => n.target)])).toEqual([]);
    await revisar();
    await page.getByRole('checkbox').check();
    await page.getByRole('button', { name: 'Acepto y continúo' }).click();
    for (const caso of ['una-por-una', 'banco-caido', 'hilo-roto']) {
      await page.goto(`./#${caso}`);
      await expect(page.locator(`[data-caso="${caso}"][aria-pressed=true]`)).toBeVisible();
      await expect(page.locator('#vista')).not.toHaveAttribute('aria-busy');
      await revisar();
      await page.getByRole('button', { name: 'No sé, dime' }).click();
      await revisar();
    }
    await page.locator('#archivo').setInputFiles('public/casos/sanas.json');
    await expect(page.locator('#propias .trazas')).toBeVisible();
    await revisar();
    for (const width of [320, 390, 821, 1280]) {
      await page.setViewportSize({ width, height: 800 });
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth), String(width)).toBeLessThanOrEqual(0);
    }
  });
}
