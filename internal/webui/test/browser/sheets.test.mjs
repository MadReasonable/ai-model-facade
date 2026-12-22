// What the admin UI's lists and checkboxes show, so that each matches what
// the gateway does with the value: the index of every backup, and the
// protocols a facade serves.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { chromePath, launch } from './chrome.mjs';
import { adminKey, signIn, start } from './gateway.mjs';

const skip = !chromePath() && 'no Chrome on the PATH; set CHROME to one';
const sleep = ms => new Promise(r => setTimeout(r, ms));

async function session(t, options) {
	const gw = await start();
	const page = await launch(options);
	t.after(async () => {
		gw.stop();
		await page.close();
	});
	return { gw, page };
}

test('every backup in the list shows its index, from -1 for the newest', { skip }, async t => {
	const { gw, page } = await session(t);
	// A save that changes nothing makes no backup, so each save follows an
	// edit, applied.
	const headers = { Authorization: 'Bearer ' + adminKey, 'Content-Type': 'application/json' };
	for (let i = 0; i < 2; i++) {
		for (const [method, path, body] of [['PUT', '/amf/config/models/swap/description', JSON.stringify('Saved ' + i)], ['POST', '/amf/config-apply'], ['POST', '/amf/config-save']]) {
			const r = await fetch(gw.url + path, { method, headers, body });
			assert.ok(r.ok, method + ' ' + path + ': ' + r.status + ' ' + await r.text());
		}
	}
	await signIn(page, gw, '#/server');
	await page.until(() => document.querySelectorAll('#backups td .badge').length === 2);
	assert.deepEqual(JSON.parse(await page.run(() => JSON.stringify([...document.querySelectorAll('#backups td .badge')].map(b => b.textContent)))), ['-1', '-2']);
	assert.deepEqual(page.problems, []);
});

// protocols is the nth protocols field's checkboxes, as each one's label,
// whether it is checked and whether it is disabled, run in the page.
const protocols = n => [...[...document.querySelectorAll('.field')].filter(f => f.querySelector('.name').textContent.startsWith('protocols'))[n].querySelectorAll('.checks label')].map(l => ({ name: l.textContent, checked: l.querySelector('input').checked, disabled: l.querySelector('input').disabled, title: l.title }));

// clickProtocol clicks the ith checkbox of the nth protocols field, run in
// the page.
const clickProtocol = (n, i) => {
	[...document.querySelectorAll('.field')].filter(f => f.querySelector('.name').textContent.startsWith('protocols'))[n].querySelectorAll('.checks input')[i].click();
	return true;
};

// draftIs waits for the draft's value at path to be want.
async function draftIs(gw, path, want) {
	let got;
	for (let i = 0; i < 80; i++) {
		got = await gw.api(path);
		if (JSON.stringify(got) === JSON.stringify(want)) {
			return;
		}
		await sleep(100);
	}
	assert.deepEqual(got, want, path);
}

test('on a facade, the last checked protocol can\'t be unchecked, while every protocol of an API can be', { skip }, async t => {
	const { gw, page } = await session(t);
	await signIn(page, gw, '#/model/swap');
	await page.until(() => [...document.querySelectorAll('.field')].some(f => f.querySelector('.name').textContent.startsWith('protocols')));
	const names = (await page.run(protocols, 0)).map(p => p.name);
	for (let i = 0; i < names.length - 1; i++) {
		await page.run(clickProtocol, 0, i);
		await draftIs(gw, '/amf/config/models/swap/protocols', names.slice(i + 1));
	}
	const last = (await page.run(protocols, 0)).at(-1);
	assert.deepEqual(last, { name: names.at(-1), checked: true, disabled: true, title: 'A facade serves at least one protocol.' });
	await page.run(clickProtocol, 0, names.length - 1);
	await sleep(500);
	assert.deepEqual(await gw.api('/amf/config/models/swap/protocols'), names.slice(-1), 'a click on the last one changes nothing');

	await page.run(() => {
		location.hash = '#/server';
		return true;
	});
	await page.until(() => [...document.querySelectorAll('.field')].some(f => f.querySelector('.name').textContent.startsWith('protocols')));
	const apiNames = (await page.run(protocols, 0)).map(p => p.name);
	for (let i = 0; i < apiNames.length; i++) {
		await page.run(clickProtocol, 0, i);
		await draftIs(gw, '/amf/config/api/openAi/protocols', apiNames.slice(i + 1));
	}
	assert.deepEqual(page.problems, []);
});
