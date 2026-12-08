import React from "react";
import { flushSync } from "react-dom";
import ReactDOM from "react-dom/client";
import App from "./App";
import { I18nProvider } from "./i18n";

const root = ReactDOM.createRoot(
  document.getElementById("root") as HTMLElement,
);
// Commit the initial bootstrapped UI synchronously so WebView2 reveals a
// populated panel immediately instead of deferring the first render.
flushSync(() => {
  root.render(
    <React.StrictMode>
      <I18nProvider>
        <App />
      </I18nProvider>
    </React.StrictMode>,
  );
});
