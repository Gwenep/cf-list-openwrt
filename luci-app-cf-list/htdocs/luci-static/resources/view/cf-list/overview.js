'use strict';
'require view';
'require form';
'require rpc';
'require uci';
'require ui';
'require poll';

var callStatus = rpc.declare({
	object: 'cf-list',
	method: 'status',
	expect: {}
});

var callLog = rpc.declare({
	object: 'cf-list',
	method: 'log',
	params: [ 'lines' ],
	expect: {}
});

var callClearLog = rpc.declare({
	object: 'cf-list',
	method: 'clear_log',
	expect: {}
});

var callTask = rpc.declare({
	object: 'cf-list',
	method: 'task',
	params: [ 'mode' ],
	expect: {}
});

var callTaskStatus = rpc.declare({
	object: 'cf-list',
	method: 'task_status',
	expect: {}
});

var callService = rpc.declare({
	object: 'cf-list',
	method: 'service',
	params: [ 'action' ],
	expect: {}
});

function esc(s) {
	return String(s == null ? '' : s)
		.replace(/&/g, '&amp;')
		.replace(/</g, '&lt;')
		.replace(/>/g, '&gt;')
		.replace(/"/g, '&quot;');
}

function fmtInterval(sec) {
	var n = parseInt(sec, 10);

	if (!n || n < 0)
		return '—';

	if (n % 3600 === 0)
		return (n / 3600) + ' ' + _('小时');

	if (n % 60 === 0)
		return (n / 60) + ' ' + _('分钟') + '（' + n + ' ' + _('秒') + '）';

	return n + ' ' + _('秒');
}

function stateHtml(st) {
	if (!st || st.running === undefined)
		return esc(_('未知'));

	if (st.running)
		return '<span style="color:#2e7d32;font-weight:bold">● ' + _('运行中') + '</span>' +
			(st.pid ? ' <small>PID ' + esc(st.pid) + '</small>' : '');

	return '<span style="color:#c62828;font-weight:bold">● ' + _('未运行') + '</span>';
}

function taskStateHtml(tk) {
	if (!tk)
		return esc(_('未知'));

	if (tk.running)
		return '<span style="color:#1565c0">' + _('运行中…') + '</span>';

	if (tk.exit === null || tk.exit === undefined)
		return esc(_('空闲'));

	if (tk.exit === 0)
		return '<span style="color:#2e7d32">' + _('上次任务成功') + '</span>';

	return '<span style="color:#c62828">' + _('上次任务失败（退出码 ') + esc(tk.exit) + '）</span>';
}

return view.extend({
	load: function() {
		return Promise.all([
			uci.load('cf_list'),
			callStatus().catch(function() { return null; }),
			callLog(120).catch(function(err) {
				return { lines: [ _('获取日志失败：') + (err && err.message ? err.message : String(err)) ] };
			}),
			callTaskStatus().catch(function() { return null; })
		]);
	},

	render: function(data) {
		var status = data[1] || {};
		var log = (data[2] && data[2].lines) || [];
		var task = data[3] || {};
		var self = this;

		var m = new form.Map('cf_list', _('Cloudflare IP 列表'),
			_('把本机公网 IPv4 / IPv6 前缀自动同步到 Cloudflare 自定义 IP 列表。'));

		var s = m.section(form.NamedSection, 'settings', 'settings');
		s.tab('status', _('状态'));
		s.tab('general', _('基本设置'));
		s.tab('advanced', _('高级设置'));
		s.tab('log', _('日志'));

		/* ---------------- 状态 ---------------- */

		var o;

		var configured = !!(uci.get('cf_list', 'settings', 'account_id') &&
			uci.get('cf_list', 'settings', 'list_id') &&
			uci.get('cf_list', 'settings', 'api_token'));

		if (!configured) {
			o = s.taboption('status', form.DummyValue, '_notice');
			o.rawhtml = true;
			o.cfgvalue = function() {
				return '<span style="color:#c62828">' +
					_('还没有填写 Cloudflare 参数，请到「基本设置」填写 Account ID / List ID / API Token，然后点「保存并应用」。') +
					'</span>';
			};
		}

		o = s.taboption('status', form.DummyValue, '_state', _('服务状态'));
		o.rawhtml = true;
		o.cfgvalue = function() { return stateHtml(status); };

		o = s.taboption('status', form.DummyValue, '_autostart', _('开机启动'));
		o.rawhtml = true;
		o.cfgvalue = function() { return status.enabled ? _('已启用') : _('未启用'); };

		o = s.taboption('status', form.DummyValue, '_version', _('程序版本'));
		o.cfgvalue = function() { return status.version || '—'; };

		o = s.taboption('status', form.DummyValue, '_interval', _('更新间隔'));
		o.cfgvalue = function() { return fmtInterval(status.interval); };

		o = s.taboption('status', form.DummyValue, '_taskstate', _('手动任务'));
		o.rawhtml = true;
		o.cfgvalue = function() { return taskStateHtml(task); };

		o = s.taboption('status', form.DummyValue, '_last', _('最近一条日志'));
		o.rawhtml = true;
		o.cfgvalue = function() {
			return log.length ? esc(log[log.length - 1]) : _('（暂无日志）');
		};

		o = s.taboption('status', form.Button, '_check');
		o.title = '&#160;';
		o.inputtitle = _('立即检测（不写入）');
		o.inputstyle = 'action';
		o.onclick = L.bind(this.handleTask, this, 'check');

		o = s.taboption('status', form.Button, '_run');
		o.title = '&#160;';
		o.inputtitle = _('立即更新');
		o.inputstyle = 'apply';
		o.onclick = L.bind(this.handleConfirmRun, this);

		o = s.taboption('status', form.Button, '_restart');
		o.title = '&#160;';
		o.inputtitle = _('重启服务');
		o.inputstyle = 'action';
		o.onclick = L.bind(this.handleRestart, this);

		o = s.taboption('status', form.DummyValue, '_taskout');
		o.render = function() {
			return E('div', { 'class': 'cbi-value' }, [
				E('div', { 'class': 'cbi-value-title' }, _('最近一次手动任务输出')),
				E('div', { 'class': 'cbi-value-field' }, [
					E('textarea', {
						'id': 'cf-list-task-out',
						'readonly': 'readonly',
						'rows': 12,
						'style': 'width:100%;font-family:monospace;font-size:12px',
						'placeholder': _('尚未运行')
					}, (task.output || []).join('\n'))
				])
			]);
		};

		/* ---------------- 基本设置 ---------------- */

		o = s.taboption('general', form.Flag, 'enabled', _('启用'),
			_('关闭后服务不会运行（配置仍保留）'));
		o.default = '1';
		o.rmempty = false;

		o = s.taboption('general', form.Value, 'account_id', _('Account ID'),
			_('Cloudflare 账号 ID（32 位十六进制）'));
		o.rmempty = false;
		o.placeholder = '0123456789abcdef0123456789abcdef';

		o = s.taboption('general', form.Value, 'list_id', _('List ID'),
			_('自定义 IP 列表的 ID'));
		o.rmempty = false;
		o.placeholder = 'fedcba9876543210fedcba9876543210';

		o = s.taboption('general', form.Value, 'api_token', _('API Token'),
			_('需要有 Account Filter Lists 的编辑权限'));
		o.rmempty = false;
		o.password = true;
		o.placeholder = 'cfat_...';

		o = s.taboption('general', form.Value, 'comment', _('备注前缀'),
			_('只增删备注以此开头的列表项（如 home / home-v6），其它项不动'));
		o.default = 'home';
		o.rmempty = false;

		o = s.taboption('general', form.Value, 'interval', _('更新间隔（秒）'),
			_('默认 900 秒（15 分钟），最小 30 秒'));
		o.default = '900';
		o.datatype = 'and(uinteger,min(30))';
		o.rmempty = false;

		o = s.taboption('general', form.Value, 'log_clear_interval', _('自动清空日志（小时）'),
			_('每多少小时清空一次日志，默认 24；填 0 表示不自动清空'));
		o.default = '24';
		o.datatype = 'and(uinteger,max(8760))';
		o.rmempty = false;

		o = s.taboption('general', form.Flag, 'ipv4', _('更新 IPv4'),
			_('把当前公网 IPv4 写入列表'));
		o.default = '1';
		o.rmempty = false;

		o = s.taboption('general', form.Flag, 'ipv6', _('更新 IPv6'),
			_('把当前公网 IPv6 / 前缀写入列表'));
		o.default = '1';
		o.rmempty = false;

		o = s.taboption('general', form.Flag, 'ipv6_local', _('从 LAN 接口获取 IPv6 前缀'),
			_('默认读 br-lan 上的地址，得到内网设备实际使用的前缀。关闭则用外部查询源（只能看到 WAN 地址，PPPoE 拨号时通常与内网前缀不同）'));
		o.default = '1';
		o.rmempty = false;
		o.depends('ipv6', '1');

		/* ---------------- 高级设置 ---------------- */

		o = s.taboption('advanced', form.Value, 'ipv6_prefix', _('IPv6 前缀长度'),
			_('写入列表的是该前缀（默认 /64），不是单个地址'));
		o.default = '64';
		o.datatype = 'range(1,128)';
		o.depends('ipv6', '1');

		o = s.taboption('advanced', form.Value, 'ipv6_interface', _('IPv6 取值接口'),
			_('读取该接口上的公网 IPv6 地址，默认 br-lan。只有在内网设备与路由器不在同一前缀时才需要改'));
		o.default = 'br-lan';
		o.optional = true;
		o.depends('ipv6_local', '1');

		o = s.taboption('advanced', form.Value, 'timeout', _('查询超时（秒）'),
			_('单个 IP 查询源的整体超时'));
		o.default = '10';
		o.datatype = 'and(uinteger,min(1),max(120))';

		o = s.taboption('advanced', form.DynamicList, 'ipv4_providers', _('IPv4 查询源'),
			_('并发请求，谁先返回合法结果用谁；留空则使用内置默认源'));
		o.datatype = 'list(string)';
		o.optional = true;
		o.placeholder = 'https://api.ip.sb/ip';

		o = s.taboption('advanced', form.DynamicList, 'ipv6_providers', _('IPv6 查询源'),
			_('并发请求，谁先返回合法结果用谁；留空则使用内置默认源'));
		o.datatype = 'list(string)';
		o.optional = true;
		o.placeholder = 'https://api6.ip.sb/ip';

		o = s.taboption('advanced', form.Value, 'api_base', _('API 地址'),
			_('一般不需要修改'));
		o.default = 'https://api.cloudflare.com/client/v4';
		o.optional = true;

		/* ---------------- 日志 ---------------- */

		o = s.taboption('log', form.DummyValue, '_log');
		o.render = function() {
			return E('div', { 'class': 'cbi-section' }, [
				E('p', { 'class': 'cbi-section-descr' }, _('最近 120 行日志（保存在 /var/log/cf-list.log）。')),
				E('textarea', {
					'id': 'cf-list-log',
					'readonly': 'readonly',
					'rows': 24,
					'style': 'width:100%;font-family:monospace;font-size:12px;white-space:pre'
				}, log.length ? log.join('\n') : _('（暂无日志）'))
			]);
		};

		o = s.taboption('log', form.Button, '_clearlog');
		o.inputtitle = _('清空日志');
		o.inputstyle = 'reset';
		o.onclick = L.bind(this.handleClearLog, this);

		return Promise.resolve(m.render()).then(function(nodes) {
			function setField(name, html) {
				var el = nodes.querySelector('[data-name="' + name + '"] .cbi-value-field');

				if (el)
					el.innerHTML = html;
			}

			function applyText(id, text) {
				var el = document.getElementById(id);

				if (!el || el.value === text)
					return;

				var atBottom = (el.scrollTop + el.clientHeight) >= (el.scrollHeight - 24);

				el.value = text;

				if (atBottom)
					el.scrollTop = el.scrollHeight;
			}

			function refresh() {
				return Promise.all([
					callStatus().catch(function() { return null; }),
					callTaskStatus().catch(function() { return null; }),
					callLog(120).catch(function() { return null; })
				]).then(function(res) {
					var st = res[0];
					var tk = res[1];
					var lg = res[2];

					if (st) {
						status = st;
						setField('_state', stateHtml(st));
						setField('_autostart', st.enabled ? _('已启用') : _('未启用'));
						setField('_version', esc(st.version || '—'));
						setField('_interval', esc(fmtInterval(st.interval)));
					}

					if (tk) {
						task = tk;
						setField('_taskstate', taskStateHtml(tk));
						applyText('cf-list-task-out', (tk.output || []).join('\n'));
					}

					if (lg) {
						var lines = lg.lines || [];

						applyText('cf-list-log', lines.join('\n'));
						setField('_last', lines.length ? esc(lines[lines.length - 1]) : _('（暂无日志）'));
					}
				});
			}

			self.refresh = refresh;

			poll.add(refresh, 5);

			return nodes;
		});
	},

	handleSaveApply: function(ev, mode) {
		// 配置已由 m.save() 提交；先重启服务再走标准的 apply/reload 流程，
		// 这样从“停用”改回“启用”时也能立即把守护进程拉起来。
		return this.handleSave(ev)
			.then(function() {
				return callService('restart').catch(function() {});
			})
			.then(function() {
				return ui.changes.apply(mode == '0');
			});
	},

	handleTask: function(mode, ev) {
		var self = this;

		return callTask(mode).then(function(res) {
			if (!res) {
				ui.addNotification(null, E('p', {}, _('无法调用 ubus 后端，请确认 cf-list 已安装并重启过 rpcd。')), 'danger');
				return;
			}

			if (res.busy) {
				ui.addNotification(null, E('p', {}, _('已有任务正在运行，请稍候。')), 'warning');
				return;
			}

			if (!res.started) {
				ui.addNotification(null, E('p', {}, _('任务启动失败。')), 'danger');
				return;
			}

			ui.addNotification(null, E('p', {},
				(mode === 'check') ? _('检测任务已启动') : _('更新任务已启动')), 'info');

			if (self.refresh)
				return self.refresh();
		}).catch(function(e) {
			ui.addNotification(null, E('p', {}, e.message), 'danger');
		});
	},

	handleClearLog: function(ev) {
		var self = this;

		return callClearLog().then(function(res) {
			if (!res || res.ok === false) {
				ui.addNotification(null, E('p', {},
					_('清空失败：') + ((res && res.error) || _('未知错误'))), 'danger');
				return;
			}

			ui.addNotification(null, E('p', {}, _('日志已清空')), 'info');

			if (self.refresh)
				return self.refresh();
		}).catch(function(e) {
			ui.addNotification(null, E('p', {}, _('清空失败：') + (e && e.message ? e.message : String(e))), 'danger');
		});
	},

	handleConfirmRun: function(ev) {
		ui.showModal(_('确认立即更新'), [
			E('p', {}, _('将立即检测本机公网 IP，并把变化写入 Cloudflare 列表。确定继续？')),
			E('div', { 'class': 'right' }, [
				E('button', { 'class': 'btn', 'click': ui.hideModal }, _('取消')),
				' ',
				E('button', {
					'class': 'cbi-button cbi-button-action important',
					'click': ui.createHandlerFn(this, 'handleRun')
				}, _('开始更新'))
			])
		]);
	},

	handleRun: function(ev) {
		ui.hideModal();
		return this.handleTask('run', ev);
	},

	handleRestart: function(ev) {
		var self = this;

		return callService('restart').then(function(res) {
			if (!res || !res.ok)
				throw new Error(_('重启失败'));

			ui.addNotification(null, E('p', {}, _('服务已重启。')), 'info');

			if (self.refresh)
				return self.refresh();
		}).catch(function(e) {
			ui.addNotification(null, E('p', {}, e.message), 'danger');
		});
	}
});
