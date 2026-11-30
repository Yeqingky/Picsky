(() => {
  const invoke = window.__TAURI__?.core?.invoke;
  if (!invoke) {
    document.body.innerHTML = "<p style='padding:24px'>请通过 Tauri 客户端启动。</p>";
    return;
  }

  const $ = (id) => document.getElementById(id);
  const elements = {
    profileSelect: $("profile-select"),
    profileAdd: $("profile-add"),
    profileRemove: $("profile-remove"),
    profileName: $("profile-name"),
    baseUrl: $("base-url"),
    apiKey: $("api-key"),
    policyId: $("policy-id"),
    autoUpload: $("auto-upload"),
    shortcut: $("shortcut"),
    autostart: $("autostart"),
    monitorState: $("monitor-state"),
    busyState: $("busy-state"),
    lastTime: $("last-time"),
    lastUrl: $("last-url"),
    lastUrlValue: $("last-url-value"),
    copyUrl: $("copy-url"),
    lastError: $("last-error"),
    lastErrorValue: $("last-error-value"),
    shortcutError: $("shortcut-error"),
    shortcutErrorValue: $("shortcut-error-value"),
    uploadNow: $("upload-now"),
    loadDrivers: $("load-drivers"),
    drivers: $("drivers"),
    save: $("save"),
    saveState: $("save-state"),
    message: $("message"),
  };

  let snapshot = null;
  let profiles = [];
  let active = 0;
  let dirty = false;
  let saving = false;

  function markDirty() {
    dirty = true;
    elements.saveState.textContent = "未保存";
    elements.saveState.classList.add("dirty");
  }

  function markClean() {
    dirty = false;
    elements.saveState.textContent = "已保存";
    elements.saveState.classList.remove("dirty");
  }

  function showMessage(text, tone = "") {
    elements.message.textContent = text;
    elements.message.className = `message ${tone}`.trim();
  }

  function syncActiveProfile() {
    const target = profiles[active];
    if (!target) return;
    target.name = elements.profileName.value;
    target.base_url = elements.baseUrl.value;
    target.api_key = elements.apiKey.value;
    const policy = elements.policyId.value.trim();
    target.policy_id = policy === "" ? null : Number(policy);
  }

  function renderProfileSelect() {
    elements.profileSelect.replaceChildren();
    profiles.forEach((profile, index) => {
      const option = document.createElement("option");
      option.value = String(index);
      option.textContent = profile.name || `配置 ${index + 1}`;
      elements.profileSelect.append(option);
    });
    elements.profileSelect.value = String(active);
    elements.profileRemove.disabled = profiles.length <= 1;
  }

  function renderProfileForm() {
    const profile = profiles[active] ?? {};
    elements.profileName.value = profile.name ?? "";
    elements.baseUrl.value = profile.base_url ?? "";
    elements.apiKey.value = profile.api_key ?? "";
    elements.policyId.value = profile.policy_id == null ? "" : String(profile.policy_id);
  }

  function renderSettings() {
    if (!snapshot) return;
    profiles = snapshot.settings.profiles.map((profile) => ({ ...profile }));
    active = snapshot.settings.active_profile;
    elements.autoUpload.checked = snapshot.settings.auto_upload;
    elements.shortcut.value = snapshot.settings.shortcut;
    elements.autostart.checked = snapshot.settings.autostart;
    renderProfileSelect();
    renderProfileForm();
  }

  function formatTime(millis) {
    if (!millis) return "-";
    const date = new Date(millis);
    return date.toLocaleString("zh-CN", { hour12: false });
  }

  function renderStatus(status) {
    const auto = snapshot?.settings?.auto_upload ?? false;
    elements.monitorState.textContent = auto ? "自动上传已开启" : "未开启";
    elements.busyState.textContent = status.busy ? "是" : "否";
    elements.lastTime.textContent = formatTime(status.last_upload_at);
    elements.lastUrl.hidden = !status.last_url;
    elements.lastUrlValue.textContent = status.last_url ?? "";
    elements.lastError.hidden = !status.last_error;
    elements.lastErrorValue.textContent = status.last_error ?? "";
    elements.shortcutError.hidden = !status.shortcut_error;
    elements.shortcutErrorValue.textContent = status.shortcut_error ?? "";
  }

  function collectSettings() {
    syncActiveProfile();
    return {
      profiles,
      active_profile: active,
      auto_upload: elements.autoUpload.checked,
      shortcut: elements.shortcut.value,
      autostart: elements.autostart.checked,
    };
  }

  async function refresh() {
    if (saving) return;
    try {
      const next = await invoke("get_state");
      snapshot = next;
      renderStatus(next.status);
      if (!dirty) {
        renderSettings();
        renderStatus(next.status);
      }
    } catch (error) {
      showMessage(String(error), "error");
    }
  }

  async function save() {
    if (saving) return;
    saving = true;
    elements.save.disabled = true;
    showMessage("保存中...");
    try {
      const saved = await invoke("save_settings", { settings: collectSettings() });
      snapshot = saved;
      renderSettings();
      renderStatus(saved.status);
      markClean();
      showMessage(
        saved.status.shortcut_error ? "配置已保存，但快捷键不可用" : "配置已保存",
        saved.status.shortcut_error ? "error" : "success",
      );
      elements.drivers.className = "badges muted";
      elements.drivers.textContent = "读取当前配置的驱动清单。";
    } catch (error) {
      showMessage(String(error), "error");
    } finally {
      saving = false;
      elements.save.disabled = false;
    }
  }

  function bindDirtyInputs() {
    const inputs = [
      elements.profileName,
      elements.baseUrl,
      elements.apiKey,
      elements.policyId,
      elements.autoUpload,
      elements.shortcut,
      elements.autostart,
    ];
    inputs.forEach((input) => {
      input.addEventListener("input", markDirty);
      input.addEventListener("change", markDirty);
    });
  }

  elements.profileSelect.addEventListener("change", () => {
    syncActiveProfile();
    active = Number(elements.profileSelect.value);
    renderProfileForm();
    markDirty();
  });

  elements.profileAdd.addEventListener("click", () => {
    syncActiveProfile();
    profiles.push({
      name: `配置 ${profiles.length + 1}`,
      base_url: "",
      api_key: "",
      policy_id: null,
    });
    active = profiles.length - 1;
    renderProfileSelect();
    renderProfileForm();
    markDirty();
  });

  elements.profileRemove.addEventListener("click", () => {
    if (profiles.length <= 1) return;
    syncActiveProfile();
    profiles.splice(active, 1);
    active = Math.min(active, profiles.length - 1);
    renderProfileSelect();
    renderProfileForm();
    markDirty();
  });

  elements.save.addEventListener("click", save);

  elements.uploadNow.addEventListener("click", async () => {
    if (dirty) {
      showMessage("请先保存配置", "error");
      return;
    }
    try {
      await invoke("upload_now");
      showMessage("已请求上传");
      setTimeout(() => void refresh(), 600);
    } catch (error) {
      showMessage(String(error), "error");
    }
  });

  elements.loadDrivers.addEventListener("click", async () => {
    if (dirty) {
      showMessage("请先保存配置再读取驱动", "error");
      return;
    }
    elements.loadDrivers.disabled = true;
    showMessage("读取驱动中...");
    try {
      const drivers = await invoke("list_drivers");
      elements.drivers.replaceChildren();
      if (!Array.isArray(drivers) || drivers.length === 0) {
        elements.drivers.className = "badges muted";
        elements.drivers.textContent = "没有可用驱动";
      } else {
        elements.drivers.className = "badges";
        drivers.forEach((driver) => {
          const badge = document.createElement("span");
          badge.className = "badge";
          badge.textContent = `${driver.label} (${driver.type})`;
          elements.drivers.append(badge);
        });
      }
      showMessage("驱动已读取", "success");
    } catch (error) {
      showMessage(String(error), "error");
    } finally {
      elements.loadDrivers.disabled = false;
    }
  });

  elements.copyUrl.addEventListener("click", async () => {
    const value = elements.lastUrlValue.textContent;
    if (!value) return;
    try {
      await navigator.clipboard.writeText(value);
      showMessage("直链已复制", "success");
    } catch {
      showMessage("复制失败，请手动选择", "error");
    }
  });

  async function boot() {
    bindDirtyInputs();
    try {
      snapshot = await invoke("get_state");
      renderSettings();
      renderStatus(snapshot.status);
      markClean();
    } catch (error) {
      showMessage(String(error), "error");
      return;
    }
    setInterval(() => void refresh(), 1500);
  }

  void boot();
})();
