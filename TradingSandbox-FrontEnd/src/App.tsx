import { Routes, Route } from 'react-router-dom';
import HomeRedirect from './components/HomeRedirect';
import RequireAuth from './components/RequireAuth';
import Login from './pages/Login';
import Register from './pages/Register';
import Dashboard from './pages/Dashboard';
import {LoggedInLayout} from "./components/LoggedInLayout.tsx";
import SearchPage from "./pages/SearchPage.tsx";
import AccountPage from "./pages/AccountPage.tsx";
import StockDetailPage from "./pages/StockDetailPage.tsx";
import NotificationsPage from "./pages/NotificationsPage.tsx";
import ForgotPasswordPage from "./pages/ForgotPasswordPage.tsx";
import ResetPasswordPage from "./pages/ResetPasswordPage.tsx";
import NotFoundPage from "./pages/NotFoundPage.tsx";
import CompleteProfilePage from "./pages/CompleteProfilePage.tsx";
import HelpPage from "./pages/HelpPage.tsx";

export default function App() {
    return (
        <Routes>
            <Route path="/" element={<HomeRedirect />} />
            <Route path="/login" element={<Login />} />
            <Route path="/register" element={<Register />} />
            <Route path="/complete-profile" element={
                <RequireAuth>
                    <CompleteProfilePage />
                </RequireAuth>
            } />
            <Route path="/forgot-password" element={<ForgotPasswordPage />} />
            <Route path="/reset-password" element={<ResetPasswordPage />} />
            <Route
                path="/dashboard"
                element={
                    <RequireAuth>
                        <LoggedInLayout>
                            <Dashboard />
                        </LoggedInLayout>
                    </RequireAuth>
                }
            />
            <Route path="/search" element={
                <RequireAuth>
                    <LoggedInLayout>
                        <SearchPage />
                    </LoggedInLayout>
                </RequireAuth>
            } />
            <Route path="/stock/:symbol" element={
                <RequireAuth>
                    <LoggedInLayout>
                        <StockDetailPage />
                    </LoggedInLayout>
                </RequireAuth>
            } />
            <Route path="/notifications" element={
                <RequireAuth>
                    <LoggedInLayout>
                        <NotificationsPage />
                    </LoggedInLayout>
                </RequireAuth>
            } />
            <Route path="/account" element={
                <RequireAuth>
                    <LoggedInLayout>
                        <AccountPage />
                    </LoggedInLayout>
                </RequireAuth>
            } />
            <Route path="/help" element={
                <RequireAuth>
                    <LoggedInLayout>
                        <HelpPage />
                    </LoggedInLayout>
                </RequireAuth>
            } />
            <Route path="*" element={<NotFoundPage />} />
        </Routes>
    );
}
