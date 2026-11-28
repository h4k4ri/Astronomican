import React from 'react';
import { useRouteError, isRouteErrorResponse, Link } from 'react-router-dom';
import { AlertTriangle, RotateCcw } from 'lucide-react';
import './ui.css';

/** Themed error screen for any route that throws while rendering. */
function RouteError() {
  const error = useRouteError();
  const notFound = isRouteErrorResponse(error) && error.status === 404;
  const detail = isRouteErrorResponse(error) ? `${error.status} ${error.statusText}` : error?.message;
  return (
    <div className="ui-route-error">
      <div className="ui-route-error__card">
        <span className="ui-route-error__icon"><AlertTriangle size={22} /></span>
        <h1>{notFound ? 'Página não encontrada' : 'Algo deu errado nesta tela'}</h1>
        <p>{notFound ? 'O endereço não existe ou foi movido.' : 'O erro foi isolado a esta página; o restante do painel continua funcionando.'}</p>
        {detail && !notFound && <pre>{detail}</pre>}
        <div className="ui-route-error__actions">
          <button type="button" className="btn btn-primary" onClick={() => window.location.reload()}>
            <RotateCcw size={16} /> Recarregar
          </button>
          <Link to="/dashboard" className="btn btn-secondary">Ir para a visão geral</Link>
        </div>
      </div>
    </div>
  );
}

export default RouteError;
