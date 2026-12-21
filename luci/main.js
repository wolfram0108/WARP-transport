'use strict';
'require view';
'require fs';

var SETTINGS = '/etc/warp-transport/ui.json';

function panelPort() {
	return fs.read(SETTINGS).then(function (body) {
		var data = JSON.parse(body);
		if (!data || !data.port) throw new Error('port is not configured');
		return data.port;
	});
}

function applyTheme(panel) {
	if (!panel.setTheme) return;
	var dark = document.documentElement.getAttribute('data-darkmode') === 'true';
	panel.setTheme(dark ? 'dark' : 'light');
}

return view.extend({
	render: function () {
		var panel = E('warp-transport-panel', { 'id': 'warp-transport' });
		new MutationObserver(function () { applyTheme(panel); }).observe(document.documentElement,
			{ attributes: true, attributeFilter: ['data-darkmode'] });
		panelPort().then(function (port) {
			var base = location.protocol + '//' + location.hostname + ':' + port;
			panel.setAttribute('data-api', base);
			if (window.customElements.get('warp-transport-panel')) {
				applyTheme(panel);
				return;
			}
			var s = E('script', { 'src': base + '/warp-panel.js' });
			s.addEventListener('load', function () { applyTheme(panel); });
			s.addEventListener('error', function () {
				panel.replaceChildren(E('p', {}, _('WARP-транспорт не отвечает на %s').format(base)));
			});
			document.head.appendChild(s);
		}).catch(function () {
			panel.replaceChildren(E('p', {}, _('WARP-транспорт: порт панели не настроен')));
		});
		return panel;
	},
	handleSave: null,
	handleSaveApply: null,
	handleReset: null
});
