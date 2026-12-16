import { ConfigProvider } from '@alifd/next';
import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import LayoutRouter from './LayoutRouter';
import { ScimExpiryNotice } from '../components/ScimExpiryNotice';
import { Refused } from '../components/Refused';
import { WrongMode } from '../components/WrongMode';
import LeftMenu from './LeftMenu';
import Header from './Header';
import { HubPicker } from '../components/HubPicker';
import { ProjectPicker } from '../components/ProjectPicker';
import QuickSearch from '../components/QuickSearch';
import './index.less';
import { LayoutMode, LayoutModes, Workspace } from '@velaux/data';
import { locationService } from '../services/LocationService';
import { menuService } from '../services/MenuService';
import { ErrorBoundary } from '../components/ErrorBoundary';
import { isPortalRoot, whenServerMode } from '../utils/hubBase';
import { onHubRefused } from '../utils/pageRefusal';
import { ErrorShow } from '../components/ErrorShow';
import { getLanguage } from '../utils/common';
import { getConfigProviderLocale } from '../utils/locale';

// sidebarCollapsedKey remembers the sidebar minimised to icons across pages
// and visits, as a query parameter would not survive the next link.
const sidebarCollapsedKey = 'sidebar-collapsed';

function readCollapsed(): boolean {
  try {
    return localStorage.getItem(sidebarCollapsedKey) === 'true';
  } catch (e) {
    return false;
  }
}

export default function MainLayout(props: any) {
  const { i18n } = useTranslation();
  const nextLocale = getConfigProviderLocale(i18n.language || getLanguage());
  const [workspace, setWorkspace] = useState<Workspace>();
  const [collapsed, setCollapsed] = useState<boolean>(readCollapsed());
  const toggleCollapsed = () => {
    setCollapsed(!collapsed);
    try {
      localStorage.setItem(sidebarCollapsedKey, String(!collapsed));
    } catch (e) {
      // A browser that refuses storage still toggles, for this page.
    }
  };
  const [mode, setMode] = useState<LayoutMode>(LayoutModes.Default);
  const query = locationService.getSearchObject();
  const path = locationService.getPathName();
  // portalRoot is a portal's own page, where a hub's search has nothing to find.
  const [portalRoot, setPortalRoot] = useState(false);
  const [modeKnown, setModeKnown] = useState(false);
  // refusals counts the hub's refusals, so one arriving after the page mounts replaces it.
  const [, setRefusals] = useState(0);
  useEffect(() => onHubRefused(() => setRefusals((n) => n + 1)), []);
  useEffect(() => {
    whenServerMode().then(() => {
      setPortalRoot(isPortalRoot());
      setModeKnown(true);
    });
  }, [path]);
  useEffect(() => {
    const layoutMode = query['layout-mode'];
    if (layoutMode && [LayoutModes.Neat, LayoutModes.NeatPro, LayoutModes.Default].includes(layoutMode as LayoutMode)) {
      setMode(layoutMode as LayoutMode);
    }
    menuService.loadPluginMenus().then(() => {
      setWorkspace(menuService.loadCurrentWorkspace());
    });
  }, [query, path]);
  return (
    <ConfigProvider locale={nextLocale}>
      <ErrorBoundary>
        {({ error, errorInfo }) => {
          if (error) {
            return <ErrorShow error={error} errorInfo={errorInfo} />;
          }
          return (
            <div className="layout">
              {mode !== LayoutModes.NeatPro && (
                <Header
                  currentWorkspace={workspace}
                  mode={mode}
                  collapsed={collapsed || mode === LayoutModes.Neat}
                  onToggleCollapsed={toggleCollapsed}
                  {...props}
                >
                  <LeftMenu {...props} collapsed={collapsed || mode === LayoutModes.Neat} />
                </Header>
              )}
              <div className="layout-shell">
                {mode !== LayoutModes.NeatPro && (
                  <div className="layout-topbar">
                    <div className="layout-topbar-start">
                      <HubPicker />
                    </div>
                    {!portalRoot && <QuickSearch userInfo={props.userInfo} />}
                    <div className="layout-topbar-end">
                      <ProjectPicker />
                    </div>
                  </div>
                )}
                <div className="layout-content">
                  <ScimExpiryNotice />
                  {/* No page mounts before the server says what it is, so one opened in the wrong mode never calls its APIs. */}
                  {!modeKnown ? null : menuService.pageMode(portalRoot) !== 'ok' ? (
                    <WrongMode mode={menuService.pageMode(portalRoot)} path={path} />
                  ) : menuService.pageRefusal(props.userInfo) ? (
                    <Refused refusal={menuService.pageRefusal(props.userInfo)!} />
                  ) : (
                    <LayoutRouter></LayoutRouter>
                  )}
                </div>
              </div>
            </div>
          );
        }}
      </ErrorBoundary>
    </ConfigProvider>
  );
}
