import React, { useState } from 'react';
import { useNavigate, useLocation } from 'react-router-dom';
import { ArrowRight, LockKeyhole, Mail } from 'lucide-react';
import { useAuth } from './context/AuthContext';
import AstronomicanIcon from '../../shared/components/AstronomicanIcon';
import './LoginPage.css';

function LoginPage() {
  const navigate = useNavigate();
  const location = useLocation();
  const { login } = useAuth();
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  const from = location.state?.from?.pathname || '/dashboard';

  const handleSubmit = async (e) => {
    e.preventDefault();
    setLoading(true);
    setError('');

    const formData = new FormData(e.target);
    const email = formData.get('email');
    const password = formData.get('password');

    try {
      if (!email || !password) {
        setError('Informe email e senha.');
        return;
      }

      await login(email, password);
      navigate(from, { replace: true });
    } catch (err) {
      setError(err.message || 'Falha ao entrar');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="login-page">
      <div className="login-shell">
        <div className="login-card">
          <div className="login-card-accent" aria-hidden="true" />
          <div className="login-header">
            <div className="login-brand-mark">
              <AstronomicanIcon size={60} glow title="Astronomican" />
              <div>
                <span>Astronomican</span>
                <strong>Proxmox Console</strong>
              </div>
            </div>
            <h2 className="login-title">Entrar no painel</h2>
            <p className="login-subtitle">Use suas credenciais para acessar a dashboard.</p>
          </div>

          <form onSubmit={handleSubmit} className="login-form">
            {error && <div className="login-error">{error}</div>}

            <div className="login-field">
              <label htmlFor="email" className="login-label">Email</label>
              <div className="login-input-wrap">
                <Mail size={18} />
                <input
                  type="email"
                  id="email"
                  name="email"
                  className="login-input"
                  placeholder="admin@astronomican.local"
                  autoComplete="email"
                  required
                />
              </div>
            </div>

            <div className="login-field">
              <label htmlFor="password" className="login-label">Senha</label>
              <div className="login-input-wrap">
                <LockKeyhole size={18} />
                <input
                  type="password"
                  id="password"
                  name="password"
                  className="login-input"
                  placeholder="Digite sua senha"
                  autoComplete="current-password"
                  required
                />
              </div>
            </div>

            <button type="submit" className="login-submit" disabled={loading}>
              <span>{loading ? 'Validando acesso...' : 'Acessar dashboard'}</span>
              <ArrowRight size={18} />
            </button>
          </form>

          <div className="login-footer-note">
            <span>Status</span>
            <strong>API local conectada via proxy do Vite</strong>
          </div>
        </div>
      </div>
    </div>
  );
}

export default LoginPage;
