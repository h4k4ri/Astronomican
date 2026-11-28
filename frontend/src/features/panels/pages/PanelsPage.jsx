import React, { useCallback, useEffect, useState } from 'react';
import { ArrowLeft, ArrowRight, LayoutGrid, Pencil, Plus, Star, Trash2, PanelsTopLeft, RefreshCw } from 'lucide-react';
import { panelsService } from '../services/panelsService';
import { PageHeader, Section, EmptyState, Loading, Modal, useConfirm, useToast } from '../../../shared/components/ui';
import PanelWidget from '../widgets/PanelWidget';
import WidgetEditor from '../widgets/WidgetEditor';
import { invalidateWidgetData } from '../widgets/data';
import '../widgets/widgets.css';

function PanelNameDialog({ panel, onSave, onClose }) {
  const [name, setName] = useState(panel?.name || '');
  const [saving, setSaving] = useState(false);
  const submit = async (e) => {
    e.preventDefault();
    if (!name.trim()) return;
    setSaving(true);
    try {
      await onSave(name.trim());
    } finally {
      setSaving(false);
    }
  };
  return (
    <Modal
      size="sm"
      icon={PanelsTopLeft}
      title={panel ? 'Renomear painel' : 'Novo painel'}
      onClose={onClose}
      footer={
        <>
          <button type="button" className="btn btn-secondary" onClick={onClose}>Cancelar</button>
          <button type="submit" form="panel-name" className="btn btn-primary" disabled={saving || !name.trim()}>
            {panel ? 'Salvar' : 'Criar'}
          </button>
        </>
      }
    >
      <form id="panel-name" onSubmit={submit}>
        <div className="form-group">
          <label className="form-label" htmlFor="panel-name-input">Nome</label>
          <input id="panel-name-input" className="form-input" value={name} maxLength={120}
            onChange={(e) => setName(e.target.value)} data-autofocus />
        </div>
      </form>
    </Modal>
  );
}

function PanelsPage() {
  const confirm = useConfirm();
  const toast = useToast();
  const [panels, setPanels] = useState([]);
  const [loading, setLoading] = useState(true);
  const [nameDialog, setNameDialog] = useState(null); // { panel? }
  const [widgetDialog, setWidgetDialog] = useState(null); // { panel, widget? }

  const load = useCallback(async () => {
    try {
      const data = await panelsService.list();
      setPanels(Array.isArray(data) ? data : []);
    } catch (err) {
      toast.error(`Falha ao carregar painéis: ${err.message}`);
    } finally {
      setLoading(false);
    }
  }, [toast]);

  useEffect(() => {
    load();
  }, [load]);

  const run = async (fn, okMessage) => {
    try {
      await fn();
      if (okMessage) toast.success(okMessage);
      await load();
      return true;
    } catch (err) {
      toast.error(err.message || 'Falha na operação');
      return false;
    }
  };

  const savePanelName = async (name) => {
    const panel = nameDialog?.panel;
    const ok = await run(
      () => (panel ? panelsService.update(panel.id, { name }) : panelsService.create(name)),
      panel ? 'Painel renomeado' : 'Painel criado',
    );
    if (ok) setNameDialog(null);
  };

  const deletePanel = async (panel) => {
    const ok = await confirm({
      title: 'Excluir painel',
      message: `O painel “${panel.name}” e seus ${panel.widgets?.length || 0} widget(s) serão removidos.`,
      confirmLabel: 'Excluir',
      danger: true,
    });
    if (ok) run(() => panelsService.remove(panel.id), 'Painel excluído');
  };

  const saveWidget = async ({ type, title, config }) => {
    const { panel, widget } = widgetDialog;
    const order = widget ? widget.order : (panel.widgets || []).reduce((m, w) => Math.max(m, w.order || 0), 0) + 1;
    await (widget
      ? panelsService.updateWidget(widget.id, { type, title, config })
      : panelsService.createWidget(panel.id, { type, title, config, order }));
    toast.success(widget ? 'Widget atualizado' : 'Widget adicionado');
    setWidgetDialog(null);
    await load();
  };

  const deleteWidget = async (widget) => {
    const ok = await confirm({ title: 'Remover widget', message: `Remover “${widget.title}”?`, confirmLabel: 'Remover', danger: true });
    if (ok) run(() => panelsService.removeWidget(widget.id), 'Widget removido');
  };

  // Swap positions with the neighbour; orders are rewritten densely so
  // legacy widgets that share an order value move predictably.
  const moveWidget = (panel, index, delta) => {
    const list = [...(panel.widgets || [])];
    const j = index + delta;
    if (j < 0 || j >= list.length) return;
    [list[index], list[j]] = [list[j], list[index]];
    run(() => Promise.all(list.map((w, i) => (w.order === i + 1 ? null : panelsService.updateWidget(w.id, { order: i + 1 })))));
  };

  if (loading) return <div className="page"><Loading /></div>;

  return (
    <div className="page">
      <PageHeader
        icon={PanelsTopLeft}
        title="Painéis"
        subtitle="Monte visões com dados reais dos seus clusters: indicadores, comparações, tendências e rankings."
        actions={
          <>
            <button type="button" className="btn btn-secondary" onClick={() => { invalidateWidgetData(); load(); }}>
              <RefreshCw size={16} /> Atualizar dados
            </button>
            <button type="button" className="btn btn-primary" onClick={() => setNameDialog({})}>
              <Plus size={16} /> Novo painel
            </button>
          </>
        }
      />

      {panels.length === 0 ? (
        <Section>
          <EmptyState
            icon={PanelsTopLeft}
            title="Nenhum painel ainda"
            description="Crie um painel e adicione widgets com métricas ao vivo dos clusters."
            action={<button type="button" className="btn btn-primary" onClick={() => setNameDialog({})}><Plus size={16} /> Criar painel</button>}
          />
        </Section>
      ) : (
        panels.map((panel) => (
          <Section
            key={panel.id}
            icon={panel.is_default ? Star : LayoutGrid}
            title={panel.name}
            subtitle={`${panel.widgets?.length || 0} widget(s)${panel.is_default ? ' · painel padrão no Dashboard' : ''}`}
            actions={
              <>
                <button type="button" className="btn btn-primary btn-sm" onClick={() => setWidgetDialog({ panel })}>
                  <Plus size={14} /> Widget
                </button>
                {!panel.is_default && (
                  <button type="button" className="btn btn-secondary btn-sm" title="Tornar padrão"
                    onClick={() => run(() => panelsService.update(panel.id, { is_default: true }), 'Painel definido como padrão')}>
                    <Star size={14} /> Padrão
                  </button>
                )}
                <button type="button" className="btn btn-secondary btn-sm" aria-label="Renomear painel" onClick={() => setNameDialog({ panel })}>
                  <Pencil size={14} />
                </button>
                <button type="button" className="btn btn-secondary btn-sm px-btn-danger-outline" aria-label="Excluir painel" onClick={() => deletePanel(panel)}>
                  <Trash2 size={14} />
                </button>
              </>
            }
          >
            {(panel.widgets || []).length === 0 ? (
              <EmptyState
                icon={LayoutGrid}
                title="Painel vazio"
                description="Adicione o primeiro widget."
                action={<button type="button" className="btn btn-secondary" onClick={() => setWidgetDialog({ panel })}><Plus size={16} /> Adicionar widget</button>}
              />
            ) : (
              <div className="pw-grid">
                {panel.widgets.map((widget, i) => (
                  <PanelWidget
                    key={widget.id}
                    widget={widget}
                    actions={
                      <>
                        <button type="button" className="ui-icon-btn" aria-label="Mover para a esquerda" disabled={i === 0} onClick={() => moveWidget(panel, i, -1)}>
                          <ArrowLeft size={14} />
                        </button>
                        <button type="button" className="ui-icon-btn" aria-label="Mover para a direita" disabled={i === panel.widgets.length - 1} onClick={() => moveWidget(panel, i, 1)}>
                          <ArrowRight size={14} />
                        </button>
                        <button type="button" className="ui-icon-btn" aria-label="Editar widget" onClick={() => setWidgetDialog({ panel, widget })}>
                          <Pencil size={14} />
                        </button>
                        <button type="button" className="ui-icon-btn" aria-label="Remover widget" onClick={() => deleteWidget(widget)}>
                          <Trash2 size={14} />
                        </button>
                      </>
                    }
                  />
                ))}
              </div>
            )}
          </Section>
        ))
      )}

      {nameDialog && <PanelNameDialog panel={nameDialog.panel} onSave={savePanelName} onClose={() => setNameDialog(null)} />}
      {widgetDialog && <WidgetEditor widget={widgetDialog.widget} onSave={saveWidget} onClose={() => setWidgetDialog(null)} />}
    </div>
  );
}

export default PanelsPage;
