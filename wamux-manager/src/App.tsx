import { lazy, Suspense } from 'react';
import { BrowserRouter, Routes, Route, Navigate } from 'react-router-dom';
import { Toaster } from 'sonner';
import ErrorBoundary from '@/components/base/ErrorBoundary';
import Layout from '@/components/base/Layout';
import useAuth from '@/hooks/useAuth';
import { DarkModeProvider } from '@/contexts/ThemeContext';

// Every page is code-split. Home and Login are lazy too: a signed-in visit
// (the common case, since the key is remembered) never needs them, and Login is
// what pulls zod and react-hook-form into the bundle (~35 kB gzipped).
const Home = lazy(() => import('@/pages/Home'));
const Login = lazy(() => import('@/pages/Login'));
const Dashboard = lazy(() => import('@/pages/Dashboard'));
const Instances = lazy(() => import('@/pages/Instances'));
const InstanceSettings = lazy(() => import('@/pages/InstanceSettings'));
const Messages = lazy(() => import('@/pages/Messages'));
const Events = lazy(() => import('@/pages/Events'));
const ApiTester = lazy(() => import('@/pages/ApiTester'));
const About = lazy(() => import('@/pages/About'));
const Terms = lazy(() => import('@/pages/Terms'));
const Privacy = lazy(() => import('@/pages/Privacy'));

function App() {
  const { isAuthenticated } = useAuth();

  // There is no license gate: a valid GLOBAL_API_KEY (isAuthenticated) is all
  // that is required. This project removed the licensing entirely.
  return (
    <DarkModeProvider>
      <ErrorBoundary>
        <BrowserRouter>
          {/* Only the public legal pages wait here. The manager's pages wait inside Layout,
              so the sidebar and header stay on screen while one loads. */}
          <Suspense fallback={null}>
            <Routes>
              {/* Landing Page - Public. The Go server only serves the SPA under
                  /manager (and /manager/*), so the landing page lives at
                  /manager when logged out and is reachable there directly. */}
              <Route path="/" element={<Home />} />
              <Route path="/manager/home" element={<Home />} />

              {/* Manager Login - Public */}
              <Route
                path="/manager/login"
                element={!isAuthenticated ? <Login /> : <Navigate to="/manager" replace />}
              />

              {/* Public legal pages, linked from the login screen. Kept under
                  /manager so the Go server's /manager/*any route serves the SPA. */}
              <Route path="/manager/terms" element={<Terms />} />
              <Route path="/manager/privacy" element={<Privacy />} />

              {/* Manager Protected Routes - require a valid API key */}
              {isAuthenticated ? (
                <Route path="/manager" element={<Layout />}>
                  <Route index element={<Dashboard />} />
                  <Route path="instances" element={<Instances />} />
                  <Route path="instances/:instanceId/settings" element={<InstanceSettings />} />
                  <Route path="messages" element={<Messages />} />
                  <Route path="events" element={<Events />} />
                  <Route path="api-tester" element={<ApiTester />} />
                  <Route path="about" element={<About />} />
                </Route>
              ) : (
                <Route path="/manager/*" element={<Navigate to="/manager/login" replace />} />
              )}

              {/* Catch all - redirect to home */}
              <Route path="*" element={<Navigate to="/" replace />} />
            </Routes>
          </Suspense>
        </BrowserRouter>
        <Toaster position="top-right" richColors />
      </ErrorBoundary>
    </DarkModeProvider>
  );
}

export default App;
