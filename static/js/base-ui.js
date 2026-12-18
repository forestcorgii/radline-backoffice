// Highlight active navigation link and manage collapsible dropdown state
function updateActiveNavLink() {
    const currentPath = window.location.pathname;

    // Highlight main links (excluding dropdown links)
    document.querySelectorAll(".sidebar-nav > a").forEach(link => {
        const href = link.getAttribute("href");
        const isActive = href === "/" ? currentPath === "/" : (currentPath.startsWith(href) || (href === "/calendar" && currentPath.startsWith("/reminders")));
        if (isActive) {
            link.classList.add("active");
        } else {
            link.classList.remove("active");
        }
    });

    // Highlight dropdown links dynamically and auto-expand active dropdowns
    document.querySelectorAll(".sidebar-dropdown").forEach(dropdown => {
        let hasActive = false;
        const links = dropdown.querySelectorAll(".sidebar-dropdown-menu a");
        // First pass: check for exact matches or child-page matches (/items/new -> /items)
        links.forEach(link => {
            const href = link.getAttribute("href");
            if (currentPath === href || currentPath.startsWith(href + "/")) {
                link.classList.add("active");
                hasActive = true;
            } else {
                link.classList.remove("active");
            }
        });
        // Second pass: if multiple links are active (e.g. /inventory + /inventory/monthly),
        // keep only the most specific (longest href) match
        const activeLinks = dropdown.querySelectorAll(".sidebar-dropdown-menu a.active");
        if (activeLinks.length > 1) {
            let longest = activeLinks[0];
            activeLinks.forEach(link => {
                if ((link.getAttribute("href") || "").length > (longest.getAttribute("href") || "").length) {
                    longest = link;
                }
            });
            activeLinks.forEach(link => {
                if (link !== longest) link.classList.remove("active");
            });
            hasActive = true;
        }
        if (hasActive) {
            dropdown.classList.add("open");
        } else {
            dropdown.classList.remove("open");
        }
    });

    // Highlight profile menu links
    document.querySelectorAll(".profile-menu-item").forEach(link => {
        const href = link.getAttribute("href");
        if (href && (currentPath === href || currentPath.startsWith(href + "/"))) {
            link.classList.add("active");
        } else {
            link.classList.remove("active");
        }
    });

    // Highlight profile button if on an admin/profile sub-page
    const profileBtn = document.getElementById("profile-chip-btn");
    if (profileBtn) {
        const isAdminPath = currentPath.startsWith("/settings/users") ||
            currentPath.startsWith("/settings/roles") ||
            currentPath.startsWith("/settings/system") ||
            currentPath.startsWith("/activity-logs");
        if (isAdminPath) {
            profileBtn.classList.add("active");
        } else {
            profileBtn.classList.remove("active");
        }
    }

    if (typeof updateDynamicQuickMenu === "function") {
        updateDynamicQuickMenu();
    }
}

// Toggle Profile Popover Sub-Menu
function toggleProfileMenu(event) {
    if (event) {
        event.preventDefault();
        event.stopPropagation();
    }
    const menu = document.getElementById("profile-menu");
    const btn = document.getElementById("profile-chip-btn");
    if (!menu) return;
    const isOpen = menu.classList.toggle("show");
    if (btn) {
        btn.setAttribute("aria-expanded", isOpen ? "true" : "false");
        const caret = btn.querySelector(".profile-chip-caret");
        if (caret) caret.style.transform = isOpen ? "rotate(180deg)" : "rotate(0deg)";
    }
}

function closeProfileMenu() {
    const menu = document.getElementById("profile-menu");
    const btn = document.getElementById("profile-chip-btn");
    if (menu) menu.classList.remove("show");
    if (btn) {
        btn.setAttribute("aria-expanded", "false");
        const caret = btn.querySelector(".profile-chip-caret");
        if (caret) caret.style.transform = "rotate(0deg)";
    }
}

// Outside click and ESC handler for Quick Create Menu & Profile Menu
document.addEventListener("click", function (evt) {
    const menu = document.getElementById("quick-create-menu");
    const btn = document.getElementById("quick-create-btn");
    const mobileBtn = evt.target.closest(".quick-create-btn-mobile");
    if (menu && menu.classList.contains("show")) {
        if (!menu.contains(evt.target) && !btn?.contains(evt.target) && !mobileBtn) {
            closeQuickCreateMenu();
        }
    }

    const profMenu = document.getElementById("profile-menu");
    const profBtn = document.getElementById("profile-chip-btn");
    if (profMenu && profMenu.classList.contains("show")) {
        if (!profMenu.contains(evt.target) && !profBtn?.contains(evt.target)) {
            closeProfileMenu();
        }
    }
});

document.addEventListener("keydown", function (evt) {
    if (evt.key === "Escape") {
        closeQuickCreateMenu();
        closeProfileMenu();
    }
});

// Toggle sidebar dropdown on desktop/mobile
function toggleSidebarDropdown(event) {
    event.preventDefault();
    // In collapsed sidebar state on desktop, dropdown menus should only be hovered, not clicked
    const sidebar = document.getElementById("sidebar");
    if (sidebar && sidebar.classList.contains("collapsed") && window.innerWidth > 768) {
        return;
    }
    const dropdown = event.currentTarget.closest(".sidebar-dropdown");
    if (dropdown) {
        dropdown.classList.toggle("open");
    }
}

// Toggle desktop sidebar collapse state
function toggleSidebarCollapse() {
    const sidebar = document.getElementById("sidebar");
    if (sidebar) {
        const isCollapsed = sidebar.classList.toggle("collapsed");
        localStorage.setItem("sidebar-collapsed", isCollapsed ? "true" : "false");
    }
}

// Toggle mobile sidebar visibility
function toggleMobileSidebar() {
    const sidebar = document.getElementById("sidebar");
    const backdrop = document.getElementById("sidebar-backdrop");
    if (sidebar && backdrop) {
        sidebar.classList.toggle("open");
        backdrop.classList.toggle("show");
    }
}

// Close mobile sidebar on navigation click
function closeMobileSidebarOnNav() {
    const sidebar = document.getElementById("sidebar");
    const backdrop = document.getElementById("sidebar-backdrop");
    if (sidebar && backdrop) {
        sidebar.classList.remove("open");
        backdrop.classList.remove("show");
    }
}

// Quick Actions dynamic handler
const QUICK_ACTION_TARGETS = {
    'receive-stock': { url: '/inventory/receiving', cardId: 'receive-stock-card', toggleFn: 'toggleReceiveStockForm' },
    'adjust-stock': { url: '/inventory/adjustments', cardId: 'adjust-stock-card', toggleFn: 'toggleAdjustStockForm' },
    'add-item': { url: '/items', cardId: 'add-item-card', toggleFn: 'toggleAddItemForm' },
    'add-brand': { url: '/brands', cardId: 'add-brand-card', toggleFn: 'toggleAddBrandForm' },
    'add-category': { url: '/categories', cardId: 'add-category-card', toggleFn: 'toggleAddCategoryForm' },
    'add-uom-setting': {
        url: '/uoms',
        candidates: [
            { cardId: 'add-conversion-card', toggleFn: 'toggleAddConversionForm' },
            { cardId: 'add-uom-card', toggleFn: 'toggleAddUomForm' },
            { cardId: 'add-uom-setting-card', toggleFn: 'toggleAddUomSettingForm' }
        ]
    },
    'add-customer': { url: '/customers', cardId: 'add-customer-card', toggleFn: 'toggleAddCustomerForm' },
    'add-supplier': { url: '/suppliers', cardId: 'add-supplier-card', toggleFn: 'toggleAddSupplierForm' },
    'record-sale': { url: '/sales', cardId: 'encode-sales-card', toggleFn: 'toggleEncodeSalesForm' },
    'add-expense': { url: '/expenses', cardId: 'add-expense-card', toggleFn: 'toggleAddExpenseForm' },
    'add-payroll': { url: '/expenses/payrolls', cardId: 'add-payroll-card', toggleFn: 'toggleAddPayrollForm' },
    'add-goal': { url: '/goals', modalId: 'add-goal-modal' },
    'add-reminder': { url: '/calendar?action=new', modalId: 'add-reminder-modal' },
    'add-user': { url: '/settings/users', modalId: 'add-user-modal' },
    'add-role': { url: '/settings/roles', modalId: 'add-role-modal' }
};

function openQuickActionTarget(action) {
    const spec = QUICK_ACTION_TARGETS[action];
    if (!spec) return false;
    if (spec.modalId) {
        const modal = document.getElementById(spec.modalId);
        if (!modal) return false;
        modal.style.display = 'flex';
        return true;
    }
    const candidates = spec.candidates || [{ cardId: spec.cardId, toggleFn: spec.toggleFn }];
    for (const { cardId, toggleFn } of candidates) {
        const card = document.getElementById(cardId);
        const fn = window[toggleFn];
        if (card && typeof fn === 'function') {
            if (getComputedStyle(card).display === 'none') {
                fn();
            } else {
                card.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
            }
            return true;
        }
    }
    return false;
}

function handleQuickAction(action, url, event) {
    if (event) event.preventDefault();
    closeQuickCreateMenu();

    if (openQuickActionTarget(action)) return;

    const targetUrl = url || (QUICK_ACTION_TARGETS[action] && QUICK_ACTION_TARGETS[action].url);
    if (targetUrl) {
        window._pendingQuickAction = QUICK_ACTION_TARGETS[action] ? action : null;
        htmx.ajax('GET', targetUrl, { target: '#main-content', pushUrl: true });
    }
}
window.handleQuickAction = handleQuickAction;

function updateDynamicQuickMenu() {
    const path = window.location.pathname;
    const menu = document.getElementById("quick-create-menu");
    const defaultGrid = document.getElementById("quick-create-default-grid");
    const dynamicList = document.getElementById("quick-create-dynamic-list");
    const titleEl = document.getElementById("quick-create-header-title");
    if (!menu || !defaultGrid || !dynamicList) return;

    const isInventory = path === "/inventory" || path.startsWith("/inventory/");
    const isMasterlist = path === "/items" || path.startsWith("/items/") ||
        path === "/brands" || path.startsWith("/brands/") ||
        path === "/categories" || path.startsWith("/categories/") ||
        path === "/customers" || path.startsWith("/customers/") ||
        path === "/suppliers" || path.startsWith("/suppliers/") ||
        path === "/uoms" || path.startsWith("/uoms/") ||
        path === "/uom-settings" || path.startsWith("/uom-settings/");
    const isUsers = path.startsWith("/settings/users");
    const isRoles = path.startsWith("/settings/roles");
    const isSales = path === "/sales" || path.startsWith("/sales/");
    const isExpenses = path === "/expenses" || path.startsWith("/expenses/");
    const isGoals = path === "/goals" || path.startsWith("/goals/");
    const isCalendar = path === "/calendar" || path.startsWith("/calendar/") ||
        path === "/reminders" || path.startsWith("/reminders/");

    const mobileBtn = document.querySelector(".quick-create-btn-mobile");

    if (isInventory) {
        menu.classList.add("dynamic-mode");
        defaultGrid.style.display = "none";
        dynamicList.style.display = "flex";
        if (mobileBtn) mobileBtn.textContent = "+ Stock";
        if (titleEl) titleEl.innerHTML = `<svg viewBox="0 0 24 24" width="13" height="13" stroke="hsl(217 91% 53%)" stroke-width="2.5" fill="none"><line x1="12" y1="5" x2="12" y2="19"></line><line x1="5" y1="12" x2="19" y2="12"></line></svg> Stock Actions`;
        dynamicList.innerHTML = `
            <a href="/inventory/receiving" onclick="handleQuickAction('receive-stock', '/inventory/receiving', event)" class="quick-create-item">
                <div class="quick-create-item-icon receiving-color">
                    <svg viewBox="0 0 24 24" width="14" height="14" stroke="currentColor" stroke-width="2" fill="none"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"></path><polyline points="7 10 12 15 17 10"></polyline><line x1="12" y1="15" x2="12" y2="3"></line></svg>
                </div>
                <div class="quick-create-item-text">
                    <span class="quick-create-item-name">+ Receive Stock</span>
                    <span class="quick-create-item-desc">Log vendor delivery</span>
                </div>
            </a>
            <a href="/inventory/adjustments" onclick="handleQuickAction('adjust-stock', '/inventory/adjustments', event)" class="quick-create-item">
                <div class="quick-create-item-icon adj-color">
                    <svg viewBox="0 0 24 24" width="14" height="14" stroke="currentColor" stroke-width="2" fill="none"><line x1="4" y1="21" x2="4" y2="14"></line><line x1="12" y1="21" x2="12" y2="12"></line><line x1="20" y1="21" x2="20" y2="16"></line></svg>
                </div>
                <div class="quick-create-item-text">
                    <span class="quick-create-item-name">+ Adjust Log</span>
                    <span class="quick-create-item-desc">Audit & correct count</span>
                </div>
            </a>
        `;
    } else if (isMasterlist && !isUsers && !isRoles) {
        menu.classList.add("dynamic-mode");
        defaultGrid.style.display = "none";
        dynamicList.style.display = "flex";
        if (mobileBtn) mobileBtn.textContent = "+ Masterlist";
        if (titleEl) titleEl.innerHTML = `<svg viewBox="0 0 24 24" width="13" height="13" stroke="hsl(217 91% 53%)" stroke-width="2.5" fill="none"><line x1="12" y1="5" x2="12" y2="19"></line><line x1="5" y1="12" x2="19" y2="12"></line></svg> Masterlist Actions`;
        dynamicList.innerHTML = `
            <a href="/items" onclick="handleQuickAction('add-item', '/items', event)" class="quick-create-item">
                <div class="quick-create-item-icon item-color">
                    <svg viewBox="0 0 24 24" width="14" height="14" stroke="currentColor" stroke-width="2" fill="none"><path d="M21 16V8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16z"></path></svg>
                </div>
                <div class="quick-create-item-text">
                    <span class="quick-create-item-name">+ Add Item</span>
                    <span class="quick-create-item-desc">Catalog item & barcode</span>
                </div>
            </a>
            <a href="/brands" onclick="handleQuickAction('add-brand', '/brands', event)" class="quick-create-item">
                <div class="quick-create-item-icon settings-color">
                    <svg viewBox="0 0 24 24" width="14" height="14" stroke="currentColor" stroke-width="2" fill="none"><circle cx="12" cy="12" r="3"></circle><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1 0 2.83 2 2 0 0 1-2.83 0l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1-2-2 2 2 0 0 1 2-2h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 0-2.83 2 2 0 0 1 2.83 0l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 2-2 2 2 0 0 1 2 2v.09a1.65 1.65 0 0 0 1.51 1V3a2 2 0 0 1 2-2 2 2 0 0 1 2 2v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 0 2 2 0 0 1 0 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 2 2 2 2 0 0 1-2 2h-.09a1.65 1.65 0 0 0-1.51 1z"></path></svg>
                </div>
                <div class="quick-create-item-text">
                    <span class="quick-create-item-name">+ Add Brand</span>
                    <span class="quick-create-item-desc">Brand classification</span>
                </div>
            </a>
            <a href="/categories" onclick="handleQuickAction('add-category', '/categories', event)" class="quick-create-item">
                <div class="quick-create-item-icon settings-color">
                    <svg viewBox="0 0 24 24" width="14" height="14" stroke="currentColor" stroke-width="2" fill="none"><rect x="3" y="3" width="7" height="7"></rect><rect x="14" y="3" width="7" height="7"></rect><rect x="14" y="14" width="7" height="7"></rect><rect x="3" y="14" width="7" height="7"></rect></svg>
                </div>
                <div class="quick-create-item-text">
                    <span class="quick-create-item-name">+ Add Category</span>
                    <span class="quick-create-item-desc">Product category</span>
                </div>
            </a>
            <a href="/uoms" onclick="handleQuickAction('add-uom-setting', '/uoms', event)" class="quick-create-item">
                <div class="quick-create-item-icon settings-color">
                    <svg viewBox="0 0 24 24" width="14" height="14" stroke="currentColor" stroke-width="2" fill="none"><path d="M4 7V4h3"></path><path d="M20 7V4h-3"></path><path d="M4 17v3h3"></path><path d="M20 17v3h-3"></path><rect x="7" y="7" width="10" height="10" rx="1"></rect></svg>
                </div>
                <div class="quick-create-item-text">
                    <span class="quick-create-item-name">+ Add UOM</span>
                    <span class="quick-create-item-desc">Units & conversion</span>
                </div>
            </a>
            <a href="/customers" onclick="handleQuickAction('add-customer', '/customers', event)" class="quick-create-item">
                <div class="quick-create-item-icon settings-color">
                    <svg viewBox="0 0 24 24" width="14" height="14" stroke="currentColor" stroke-width="2" fill="none"><path d="M17 21v-2a4 4 0 0 0-4-4H5a4 4 0 0 0-4 4v2"></path><circle cx="9" cy="7" r="4"></circle><path d="M23 21v-2a4 4 0 0 0-3-3.87"></path><path d="M16 3.13a4 4 0 0 1 0 7.75"></path></svg>
                </div>
                <div class="quick-create-item-text">
                    <span class="quick-create-item-name">+ Add Customer</span>
                    <span class="quick-create-item-desc">Client directory & TIN</span>
                </div>
            </a>
            <a href="/suppliers" onclick="handleQuickAction('add-supplier', '/suppliers', event)" class="quick-create-item">
                <div class="quick-create-item-icon settings-color">
                    <svg viewBox="0 0 24 24" width="14" height="14" stroke="currentColor" stroke-width="2" fill="none"><rect x="1" y="3" width="15" height="13"></rect><polygon points="16 8 20 8 23 11 23 16 16 16 16 8"></polygon><circle cx="5.5" cy="18.5" r="2.5"></circle><circle cx="18.5" cy="18.5" r="2.5"></circle></svg>
                </div>
                <div class="quick-create-item-text">
                    <span class="quick-create-item-name">+ Add Supplier</span>
                    <span class="quick-create-item-desc">Supplier directory & TIN</span>
                </div>
            </a>
        `;
    } else if (isSales) {
        menu.classList.add("dynamic-mode");
        defaultGrid.style.display = "none";
        dynamicList.style.display = "flex";
        if (mobileBtn) mobileBtn.textContent = "+ Sale";
        if (titleEl) titleEl.innerHTML = `<svg viewBox="0 0 24 24" width="13" height="13" stroke="hsl(217 91% 53%)" stroke-width="2.5" fill="none"><line x1="12" y1="5" x2="12" y2="19"></line><line x1="5" y1="12" x2="19" y2="12"></line></svg> Sales Actions`;
        dynamicList.innerHTML = `
            <a href="/sales" onclick="handleQuickAction('record-sale', '/sales', event)" class="quick-create-item">
                <div class="quick-create-item-icon sales-color">
                    <svg viewBox="0 0 24 24" width="14" height="14" stroke="currentColor" stroke-width="2" fill="none"><line x1="12" y1="1" x2="12" y2="23"></line><path d="M17 5H9.5a3.5 3.5 0 0 0 0 7h5a3.5 3.5 0 0 1 0 7H6"></path></svg>
                </div>
                <div class="quick-create-item-text">
                    <span class="quick-create-item-name">+ Record Sale</span>
                    <span class="quick-create-item-desc">Customer invoice / receipt</span>
                </div>
            </a>
        `;
    } else if (isExpenses) {
        menu.classList.add("dynamic-mode");
        defaultGrid.style.display = "none";
        dynamicList.style.display = "flex";
        if (mobileBtn) mobileBtn.textContent = "+ Expense";
        if (titleEl) titleEl.innerHTML = `<svg viewBox="0 0 24 24" width="13" height="13" stroke="hsl(217 91% 53%)" stroke-width="2.5" fill="none"><line x1="12" y1="5" x2="12" y2="19"></line><line x1="5" y1="12" x2="19" y2="12"></line></svg> Expense Actions`;
        dynamicList.innerHTML = `
            <a href="/expenses" onclick="handleQuickAction('add-expense', '/expenses', event)" class="quick-create-item">
                <div class="quick-create-item-icon receiving-color">
                    <svg viewBox="0 0 24 24" width="14" height="14" stroke="currentColor" stroke-width="2" fill="none"><rect x="2" y="5" width="20" height="14" rx="2"></rect><line x1="2" y1="10" x2="22" y2="10"></line></svg>
                </div>
                <div class="quick-create-item-text">
                    <span class="quick-create-item-name">+ New Expense</span>
                    <span class="quick-create-item-desc">Record operating bill</span>
                </div>
            </a>
            <a href="/expenses/payrolls" onclick="handleQuickAction('add-payroll', '/expenses/payrolls', event)" class="quick-create-item">
                <div class="quick-create-item-icon receiving-color">
                    <svg viewBox="0 0 24 24" width="14" height="14" stroke="currentColor" stroke-width="2" fill="none"><path d="M17 21v-2a4 4 0 0 0-4-4H5a4 4 0 0 0-4 4v2"></path><circle cx="9" cy="7" r="4"></circle></svg>
                </div>
                <div class="quick-create-item-text">
                    <span class="quick-create-item-name">+ New Payroll</span>
                    <span class="quick-create-item-desc">Record employee salary</span>
                </div>
            </a>
        `;
    } else if (isGoals) {
        menu.classList.add("dynamic-mode");
        defaultGrid.style.display = "none";
        dynamicList.style.display = "flex";
        if (mobileBtn) mobileBtn.textContent = "+ Goal";
        if (titleEl) titleEl.innerHTML = `<svg viewBox="0 0 24 24" width="13" height="13" stroke="hsl(217 91% 53%)" stroke-width="2.5" fill="none"><line x1="12" y1="5" x2="12" y2="19"></line><line x1="5" y1="12" x2="19" y2="12"></line></svg> Earning Goals`;
        dynamicList.innerHTML = `
            <a href="/goals" onclick="handleQuickAction('add-goal', '/goals', event)" class="quick-create-item">
                <div class="quick-create-item-icon sales-color">
                    <svg viewBox="0 0 24 24" width="14" height="14" stroke="currentColor" stroke-width="2" fill="none"><circle cx="12" cy="12" r="10"></circle><circle cx="12" cy="12" r="6"></circle></svg>
                </div>
                <div class="quick-create-item-text">
                    <span class="quick-create-item-name">+ Set Earning Goal</span>
                    <span class="quick-create-item-desc">Set revenue target</span>
                </div>
            </a>
        `;
    } else if (isCalendar) {
        menu.classList.add("dynamic-mode");
        defaultGrid.style.display = "none";
        dynamicList.style.display = "flex";
        if (mobileBtn) mobileBtn.textContent = "+ Reminder";
        if (titleEl) titleEl.innerHTML = `<svg viewBox="0 0 24 24" width="13" height="13" stroke="hsl(217 91% 53%)" stroke-width="2.5" fill="none"><line x1="12" y1="5" x2="12" y2="19"></line><line x1="5" y1="12" x2="19" y2="12"></line></svg> Calendar Actions`;
        dynamicList.innerHTML = `
            <a href="/calendar?action=new" onclick="handleQuickAction('add-reminder', '/calendar?action=new', event)" class="quick-create-item">
                <div class="quick-create-item-icon reminder-color">
                    <svg viewBox="0 0 24 24" width="14" height="14" stroke="currentColor" stroke-width="2" fill="none"><rect x="3" y="4" width="18" height="18" rx="2" ry="2"></rect><line x1="16" y1="2" x2="16" y2="6"></line><line x1="8" y1="2" x2="8" y2="6"></line><line x1="3" y1="10" x2="21" y2="10"></line></svg>
                </div>
                <div class="quick-create-item-text">
                    <span class="quick-create-item-name">+ Add Reminder</span>
                    <span class="quick-create-item-desc">Task deadline & alert</span>
                </div>
            </a>
        `;
    } else if (isUsers || isRoles) {
        menu.classList.add("dynamic-mode");
        defaultGrid.style.display = "none";
        dynamicList.style.display = "flex";
        if (mobileBtn) mobileBtn.textContent = "+ Admin";
        if (titleEl) titleEl.innerHTML = `<svg viewBox="0 0 24 24" width="13" height="13" stroke="hsl(217 91% 53%)" stroke-width="2.5" fill="none"><line x1="12" y1="5" x2="12" y2="19"></line><line x1="5" y1="12" x2="19" y2="12"></line></svg> Admin Actions`;
        dynamicList.innerHTML = `
            <a href="/settings/users" onclick="handleQuickAction('add-user', '/settings/users', event)" class="quick-create-item">
                <div class="quick-create-item-icon settings-color">
                    <svg viewBox="0 0 24 24" width="14" height="14" stroke="currentColor" stroke-width="2" fill="none"><path d="M20 21v-2a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v2"></path><circle cx="12" cy="7" r="4"></circle></svg>
                </div>
                <div class="quick-create-item-text">
                    <span class="quick-create-item-name">+ Add User</span>
                    <span class="quick-create-item-desc">Create operator account</span>
                </div>
            </a>
            <a href="/settings/roles" onclick="handleQuickAction('add-role', '/settings/roles', event)" class="quick-create-item">
                <div class="quick-create-item-icon settings-color">
                    <svg viewBox="0 0 24 24" width="14" height="14" stroke="currentColor" stroke-width="2" fill="none"><circle cx="12" cy="12" r="3"></circle><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1 0 2.83 2 2 0 0 1-2.83 0l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1-2-2 2 2 0 0 1 2-2h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 0-2.83 2 2 0 0 1 2.83 0l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 2-2 2 2 0 0 1 2 2v.09a1.65 1.65 0 0 0 1.51 1V3a2 2 0 0 1 2-2 2 2 0 0 1 2 2v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 0 2 2 0 0 1 0 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 2 2 2 2 0 0 1-2 2h-.09a1.65 1.65 0 0 0-1.51 1z"></path></svg>
                </div>
                <div class="quick-create-item-text">
                    <span class="quick-create-item-name">+ Create Role</span>
                    <span class="quick-create-item-desc">Role & permissions</span>
                </div>
            </a>
        `;
    } else {
        // Default: Show all buttons!
        menu.classList.remove("dynamic-mode");
        defaultGrid.style.display = "grid";
        dynamicList.style.display = "none";
        if (mobileBtn) mobileBtn.textContent = "+ New";
        if (titleEl) titleEl.innerHTML = `<svg viewBox="0 0 24 24" width="13" height="13" stroke="hsl(217 91% 53%)" stroke-width="2.5" fill="none"><line x1="12" y1="5" x2="12" y2="19"></line><line x1="5" y1="12" x2="19" y2="12"></line></svg> Quick Actions`;
    }
}
window.updateDynamicQuickMenu = updateDynamicQuickMenu;

// Position Quick Create Menu relative to trigger button on desktop (CSS handles <= 768px)
function positionQuickCreateMenu() {
    const menu = document.getElementById("quick-create-menu");
    if (!menu || !menu.classList.contains("show")) return;
    if (window.innerWidth <= 768) {
        menu.style.top = "";
        menu.style.left = "";
        menu.style.right = "";
        menu.style.maxHeight = "";
        menu.style.maxWidth = "";
        return;
    }
    const btn = document.getElementById("quick-create-btn");
    const sidebar = document.getElementById("sidebar");
    if (!btn) return;
    const rect = btn.getBoundingClientRect();
    const isCollapsed = sidebar && sidebar.classList.contains("collapsed");
    const topPos = isCollapsed ? Math.max(12, rect.top) : (rect.bottom + 4);
    const leftPos = isCollapsed ? (rect.right + 8) : rect.left;
    menu.style.top = topPos + "px";
    menu.style.left = leftPos + "px";
    menu.style.right = "auto";
    menu.style.maxHeight = Math.max(180, window.innerHeight - topPos - 16) + "px";
    menu.style.maxWidth = menu.classList.contains("dynamic-mode")
        ? ""
        : Math.max(240, window.innerWidth - leftPos - 16) + "px";
}

// Toggle QuickBooks "+ New" Quick Create Menu
function toggleQuickCreateMenu(event) {
    if (event) {
        event.preventDefault();
        event.stopPropagation();
    }
    const menu = document.getElementById("quick-create-menu");
    const btn = document.getElementById("quick-create-btn");
    if (!menu) return;
    const isOpen = menu.classList.toggle("show");
    if (btn) btn.setAttribute("aria-expanded", isOpen ? "true" : "false");
    if (isOpen) positionQuickCreateMenu();
}

window.addEventListener("resize", positionQuickCreateMenu);

function closeQuickCreateMenu() {
    const menu = document.getElementById("quick-create-menu");
    const btn = document.getElementById("quick-create-btn");
    if (menu) menu.classList.remove("show");
    if (btn) btn.setAttribute("aria-expanded", "false");
    closeMobileSidebarOnNav();
}

document.addEventListener("DOMContentLoaded", updateActiveNavLink);
document.body.addEventListener("htmx:afterSettle", function (evt) {
    updateActiveNavLink();
    if (evt.detail.target && evt.detail.target.id === "main-content" && window._pendingQuickAction) {
        const pending = window._pendingQuickAction;
        window._pendingQuickAction = null;
        openQuickActionTarget(pending);
    }
});
document.body.addEventListener("htmx:historyRestore", updateActiveNavLink);
document.body.addEventListener("htmx:afterSwap", function (evt) {
    if (evt.detail.target && evt.detail.target.id === "main-content") {
        window.scrollTo(0, 0);
    }
});

// Helper function to show Toast notifications
function showToast(message, type) {
    type = type || 'info';
    message = message || '';

    const container = document.getElementById('toast-container');
    if (!container) return;

    const toast = document.createElement('div');
    toast.className = `toast toast-${type}`;

    // Icon based on type
    let icon = 'ℹ️';
    if (type === 'success') icon = '✅';
    if (type === 'error') icon = '❌';
    if (type === 'warning') icon = '⚠️';

    const iconSpan = document.createElement('span');
    iconSpan.style.marginRight = '0.5rem';
    iconSpan.textContent = icon;
    toast.appendChild(iconSpan);

    const textSpan = document.createElement('span');
    textSpan.textContent = message;
    toast.appendChild(textSpan);

    container.appendChild(toast);

    // Auto-remove toast
    setTimeout(() => {
        toast.style.animation = 'fadeOut 0.5s ease forwards';
        setTimeout(() => {
            toast.remove();
        }, 500);
    }, 4000);
}
window.showToast = showToast;

// Searchable Dropdown & Directory Autocomplete Caches
const _itemSearchHtmlCache = new Map();
const _customerSearchCache = new Map();
const _supplierSearchCache = new Map();

function clearSearchCaches() {
    _itemSearchHtmlCache.clear();
    _customerSearchCache.clear();
    _supplierSearchCache.clear();
}
window.clearSearchCaches = clearSearchCaches;

// Toast notifications listener for HX-Trigger headers
document.body.addEventListener('show-toast', function (evt) {
    const type = (evt.detail && evt.detail.type) || 'info';
    const message = (evt.detail && evt.detail.message) || '';
    showToast(message, type);

    if (type === 'success') {
        const lowerMsg = message.toLowerCase();
        if (lowerMsg.includes('item') || lowerMsg.includes('customer') || lowerMsg.includes('uom') || lowerMsg.includes('brand') || lowerMsg.includes('category')) {
            clearSearchCaches();
        }
    }
});

// Global HTMX error handling
document.body.addEventListener('htmx:responseError', function (evt) {
    window._pendingQuickAction = null;
    const xhr = evt.detail && evt.detail.xhr;
    const status = xhr ? xhr.status : 0;
    let msg = 'Request failed';
    if (xhr && xhr.responseText && xhr.responseText.length < 200 && !xhr.responseText.trim().startsWith('<')) {
        msg = xhr.responseText.trim();
    } else if (status) {
        msg = `Server error (${status}) — unable to complete request.`;
    }
    showToast(msg, 'error');
});

document.body.addEventListener('htmx:sendError', function () {
    window._pendingQuickAction = null;
    showToast('Network error — unable to reach server.', 'error');
});

// Clear search caches on item/customer mutation triggers
['item-added', 'item-updated', 'customer-added', 'customer-updated', 'uom-added', 'uom-setting-added'].forEach(evtName => {
    document.body.addEventListener(evtName, clearSearchCaches);
});

// High-Performance Searchable Dropdown Engine
let _dropdownFetchAbortCtrl = null;
let _ddScrollRaf = null;

function updateDropdownPosition(input) {
    const container = input.closest('.searchable-dropdown');
    if (!container) return;
    const list = container.querySelector('.dropdown-list');
    if (!list || list.style.display === 'none') return;

    const rect = input.getBoundingClientRect();
    const minWidth = Math.max(rect.width, 260);
    const maxRight = window.innerWidth - 12;
    let leftPos = rect.left;
    if (leftPos + minWidth > maxRight) {
        leftPos = Math.max(12, maxRight - minWidth);
    }

    list.style.position = 'fixed';
    list.style.left = leftPos + 'px';
    list.style.width = minWidth + 'px';
    list.style.zIndex = '999999';
    list.style.marginTop = '0px';

    const spaceBelow = window.innerHeight - rect.bottom - 12;
    const spaceAbove = rect.top - 12;
    const listHeight = Math.min(list.scrollHeight || 240, 260);

    if (spaceBelow < 180 && spaceAbove > spaceBelow) {
        const availH = Math.min(260, Math.max(120, spaceAbove));
        list.style.maxHeight = availH + 'px';
        list.style.top = 'auto';
        list.style.bottom = (window.innerHeight - rect.top + 4) + 'px';
    } else {
        const availH = Math.min(260, Math.max(140, spaceBelow));
        list.style.maxHeight = availH + 'px';
        list.style.bottom = 'auto';
        list.style.top = (rect.bottom + 4) + 'px';
    }
}

function cleanupDropdownState(container) {
    if (!container) return;
    container.classList.remove('active');
    const card = container.closest('.card');
    if (card) card.classList.remove('has-dropdown');
    const form = container.closest('form');
    if (form) form.classList.remove('has-dropdown');
    const tableContainer = container.closest('.table-container');
    if (tableContainer) tableContainer.classList.remove('has-dropdown');
    const row = container.closest('tr, .tr, .item-grid-row');
    if (row) row.classList.remove('active-dropdown-row');
    const cell = container.closest('td, .td');
    if (cell) cell.classList.remove('active-dropdown-cell');
}

function showDropdown(input) {
    const container = input.closest('.searchable-dropdown');
    if (!container) return;
    container.classList.add('active');
    const card = input.closest('.card');
    if (card) card.classList.add('has-dropdown');
    const form = input.closest('form');
    if (form) form.classList.add('has-dropdown');
    const tableContainer = input.closest('.table-container');
    if (tableContainer) tableContainer.classList.add('has-dropdown');
    const row = input.closest('tr, .tr, .item-grid-row');
    if (row) {
        document.querySelectorAll('tr.active-dropdown-row, .tr.active-dropdown-row, .item-grid-row.active-dropdown-row').forEach(r => r.classList.remove('active-dropdown-row'));
        row.classList.add('active-dropdown-row');
    }
    const cell = input.closest('td, .td');
    if (cell) {
        document.querySelectorAll('td.active-dropdown-cell, .td.active-dropdown-cell').forEach(c => c.classList.remove('active-dropdown-cell'));
        cell.classList.add('active-dropdown-cell');
    }
    const list = container.querySelector('.dropdown-list');
    if (list) {
        document.querySelectorAll('.dropdown-list').forEach(l => {
            if (l !== list) l.style.display = 'none';
        });
        list.style.display = 'block';
        filterDropdown(input, true);
    }
}

function hideDropdown(input) {
    setTimeout(() => {
        const container = input.closest('.searchable-dropdown');
        if (!container) return;
        cleanupDropdownState(container);
        const list = container.querySelector('.dropdown-list');
        if (list) {
            list.style.display = 'none';
            const hidden = container.querySelector('input[type="hidden"]');
            if (input.value.trim() === '') {
                if (hidden && hidden.value !== '' && hidden.value !== '0') {
                    hidden.value = '';
                    if (window.htmx) {
                        htmx.trigger(hidden, 'change');
                    }
                    hidden.dispatchEvent(new Event('change', { bubbles: true }));
                }
            } else {
                const currentText = input.value.trim().toLowerCase();
                const items = container.querySelectorAll('.dropdown-item');
                let match = null;
                for (const item of items) {
                    const desc = (item.getAttribute('data-description') || '').toLowerCase();
                    const code = (item.getAttribute('data-code') || '').toLowerCase();
                    if (desc === currentText || (code && code === currentText)) {
                        match = item;
                        break;
                    }
                }
                if (match) {
                    const selectedId = match.getAttribute('data-id');
                    input.value = match.getAttribute('data-description');
                    if (hidden && hidden.value !== selectedId) {
                        hidden.value = selectedId;
                        if (window.htmx) {
                            htmx.trigger(hidden, 'change');
                        }
                        hidden.dispatchEvent(new Event('change', { bubbles: true }));
                    }
                } else if (hidden && hidden.value && hidden.value !== '0') {
                    for (const item of items) {
                        if (item.getAttribute('data-id') === hidden.value) {
                            input.value = item.getAttribute('data-description');
                            break;
                        }
                    }
                }
            }
        }
    }, 180);
}

function applyClientFilterOnList(container, filterStr) {
    const list = container.querySelector('.dropdown-list');
    if (!list) return;
    const tokens = filterStr.toLowerCase().split(/\s+/).filter(Boolean);
    const items = list.querySelectorAll('.dropdown-item');
    const MAX_VISIBLE = 50;
    let visibleCount = 0;
    let firstVisible = null;

    for (let i = 0; i < items.length; i++) {
        const item = items[i];
        item.classList.remove('active');
        if (visibleCount >= MAX_VISIBLE) {
            item.style.display = 'none';
            continue;
        }
        if (tokens.length === 0) {
            item.style.display = '';
            if (!firstVisible) firstVisible = item;
            visibleCount++;
            continue;
        }
        const desc = (item.getAttribute('data-description') || item.textContent || '').toLowerCase();
        const code = (item.getAttribute('data-code') || '').toLowerCase();
        let allMatch = true;
        for (let t = 0; t < tokens.length; t++) {
            const tok = tokens[t];
            if (!desc.includes(tok) && !code.includes(tok)) {
                allMatch = false;
                break;
            }
        }
        if (allMatch) {
            item.style.display = '';
            if (!firstVisible) firstVisible = item;
            visibleCount++;
        } else {
            item.style.display = 'none';
        }
    }

    if (firstVisible) {
        firstVisible.classList.add('active');
    }

    let emptyEl = list.querySelector('.dropdown-empty');
    if (visibleCount === 0 && items.length > 0) {
        if (!emptyEl) {
            emptyEl = document.createElement('div');
            emptyEl.className = 'dropdown-empty';
            emptyEl.textContent = 'No matching items found';
            const addNew = list.querySelector('.dropdown-add-new');
            if (addNew) {
                list.insertBefore(emptyEl, addNew);
            } else {
                list.appendChild(emptyEl);
            }
        }
        emptyEl.style.display = 'block';
    } else if (emptyEl) {
        emptyEl.style.display = 'none';
    }
}

let _dropdownSearchTimer = null;
function filterDropdown(input, isInitialOpen) {
    const container = input.closest('.searchable-dropdown');
    if (!container) return;
    const hidden = container.querySelector('input[type="hidden"]');
    const isItemDropdown = hidden && (hidden.name === 'item_id' || hidden.id === 'item_id');
    const queryStr = input.value.trim();

    // If opening a dropdown that already has a selected item value matching the input text,
    // show all initial items on open so the user can browse or type to filter immediately.
    let clientFilterQuery = queryStr;
    if (isInitialOpen && hidden && hidden.value && hidden.value !== '0') {
        const selectedNode = container.querySelector(`.dropdown-item[data-id="${hidden.value}"]`);
        if (selectedNode && (selectedNode.getAttribute('data-description') || '') === queryStr) {
            clientFilterQuery = '';
        }
    }

    // 1. Instant client-side filtering on items currently in DOM (<1ms response, capped at 50 visible items)
    applyClientFilterOnList(container, clientFilterQuery);
    updateDropdownPosition(input);

    // 2. Supplement with indexed server catalog fetch for item dropdowns
    if (isItemDropdown) {
        if (isInitialOpen && clientFilterQuery === '' && container.querySelectorAll('.dropdown-item').length >= 15) {
            return;
        }
        clearTimeout(_dropdownSearchTimer);
        if (_dropdownFetchAbortCtrl) {
            _dropdownFetchAbortCtrl.abort();
            _dropdownFetchAbortCtrl = null;
        }

        const fetchQuery = isInitialOpen && clientFilterQuery === '' ? '' : queryStr;

        // If cached in memory, apply immediately with 0 network latency!
        if (_itemSearchHtmlCache.has(fetchQuery)) {
            const list = container.querySelector('.dropdown-list');
            if (list) {
                list.innerHTML = _itemSearchHtmlCache.get(fetchQuery);
                const first = list.querySelector('.dropdown-item');
                if (first) first.classList.add('active');
                updateDropdownPosition(input);
            }
            return;
        }

        // Rapid debounce (60ms) with AbortController for background server fetch
        _dropdownSearchTimer = setTimeout(() => {
            _dropdownFetchAbortCtrl = new AbortController();
            fetch('/items/search?q=' + encodeURIComponent(fetchQuery) + '&limit=50', {
                signal: _dropdownFetchAbortCtrl.signal
            })
                .then(res => {
                    if (!res.ok || res.redirected || (res.url && res.url.includes('/login'))) return null;
                    return res.text();
                })
                .then(html => {
                    if (html === null) return;
                    const finalHtml = html.trim() !== ''
                        ? html
                        : '<div class="dropdown-empty">No matching catalog items found</div>';
                    if (_itemSearchHtmlCache.size >= 150) {
                        const firstKey = _itemSearchHtmlCache.keys().next().value;
                        _itemSearchHtmlCache.delete(firstKey);
                    }
                    _itemSearchHtmlCache.set(fetchQuery, finalHtml);
                    if (input.value.trim() === queryStr) {
                        const list = container.querySelector('.dropdown-list');
                        if (!list) return;
                        list.innerHTML = finalHtml;
                        const first = list.querySelector('.dropdown-item');
                        if (first) first.classList.add('active');
                        updateDropdownPosition(input);
                    }
                })
                .catch(err => {
                    if (err && err.name !== 'AbortError') {
                        console.error("Error querying items:", err);
                    }
                });
        }, 60);
    }
}

function selectDropdownItem(item) {
    const container = item.closest('.searchable-dropdown');
    if (!container) return;
    const input = container.querySelector('.dropdown-search');
    const hidden = container.querySelector('input[type="hidden"]');

    const selectedId = item.getAttribute('data-id');
    const description = item.getAttribute('data-description') || item.textContent.trim();
    const uom = item.getAttribute('data-uom');

    if (input) input.value = description;

    // Support UOM Conversion Form (#uom_base_val) when selecting an item
    const baseUomInput = document.getElementById('uom_base_val');
    if (baseUomInput && container.closest('#add-conversion-card')) {
        baseUomInput.value = uom || '';
    }

    let willSwap = false;
    if (hidden) {
        const oldVal = hidden.value;
        hidden.value = selectedId;
        const hasHxGet = hidden.hasAttribute('hx-get') || hidden.hasAttribute('hx-post');
        if (oldVal !== selectedId || hidden.name === 'item_id') {
            if (hidden.name === 'item_id' && hasHxGet) {
                const itemRow = input.closest('#receiving-items-tbody tr, #adjustment-items-tbody tr, #sales-items-tbody tr, .item-grid-row');
                const tbody = itemRow ? itemRow.parentElement : null;
                if (tbody) {
                    willSwap = true;
                    const rowIndex = Array.from(tbody.children).indexOf(itemRow);
                    const handleRowSwap = function () {
                        tbody.removeEventListener('htmx:afterSwap', handleRowSwap);
                        setTimeout(() => {
                            const newRow = tbody.children[rowIndex];
                            if (newRow) {
                                const inputs = Array.from(newRow.querySelectorAll('input:not([type="hidden"]):not([readonly]):not([disabled]), select:not([readonly]):not([disabled])'));
                                if (inputs.length > 1) {
                                    const nextInput = inputs[1];
                                    nextInput.focus();
                                    if (nextInput.select && nextInput.type === 'text') nextInput.select();
                                }
                            }
                        }, 50);
                    };
                    tbody.addEventListener('htmx:afterSwap', handleRowSwap);
                    setTimeout(() => {
                        tbody.removeEventListener('htmx:afterSwap', handleRowSwap);
                    }, 2000);
                }
            }
            if (window.htmx && hasHxGet) {
                htmx.trigger(hidden, 'change');
            }
            hidden.dispatchEvent(new Event('change', { bubbles: true }));
        }
    }

    if (uom && !scanRow) {
        const uomInput = container.closest('form')?.querySelector('#uom, #uom-inline-uom, [name="uom"]');
        if (uomInput && !uomInput.closest('.searchable-dropdown')) {
            uomInput.value = uom;
        }
    }

    const list = container.querySelector('.dropdown-list');
    if (list) list.style.display = 'none';
    cleanupDropdownState(container);

    if (!willSwap && input) {
        const itemRow = input.closest('#receiving-items-tbody tr, #adjustment-items-tbody tr, #sales-items-tbody tr, .item-grid-row');
        if (itemRow) {
            const inputs = Array.from(itemRow.querySelectorAll('input:not([type="hidden"]):not([readonly]):not([disabled]), select:not([readonly]):not([disabled])'));
            const index = inputs.indexOf(input);
            if (index !== -1 && index < inputs.length - 1) {
                const nextInput = inputs[index + 1];
                nextInput.focus();
                if (nextInput.select && nextInput.type === 'text') {
                    nextInput.select();
                }
            }
        }
    }
}

function handleDropdownKeydown(event, input) {
    const container = input.closest('.searchable-dropdown');
    if (!container) return;
    const list = container.querySelector('.dropdown-list');
    if (!list || list.style.display === 'none') {
        if (event.key === 'ArrowDown') {
            showDropdown(input);
            event.preventDefault();
        }
        return;
    }

    const visibleItems = Array.from(container.querySelectorAll('.dropdown-item')).filter(item => item.style.display !== 'none');
    if (visibleItems.length === 0) {
        if (event.key === 'Escape') {
            event.preventDefault();
            list.style.display = 'none';
            cleanupDropdownState(container);
            input.blur();
        }
        return;
    }

    let activeIndex = visibleItems.findIndex(item => item.classList.contains('active'));

    if (event.key === 'ArrowDown') {
        event.preventDefault();
        if (activeIndex >= 0) visibleItems[activeIndex].classList.remove('active');
        activeIndex = (activeIndex + 1) % visibleItems.length;
        visibleItems[activeIndex].classList.add('active');
        visibleItems[activeIndex].scrollIntoView({ block: 'nearest' });
    } else if (event.key === 'ArrowUp') {
        event.preventDefault();
        if (activeIndex >= 0) visibleItems[activeIndex].classList.remove('active');
        activeIndex = (activeIndex - 1 + visibleItems.length) % visibleItems.length;
        visibleItems[activeIndex].classList.add('active');
        visibleItems[activeIndex].scrollIntoView({ block: 'nearest' });
    } else if (event.key === 'Enter') {
        event.preventDefault();
        event.stopPropagation();
        if (activeIndex >= 0) {
            selectDropdownItem(visibleItems[activeIndex]);
        } else {
            selectDropdownItem(visibleItems[0]);
        }
    } else if (event.key === 'Escape') {
        event.preventDefault();
        list.style.display = 'none';
        cleanupDropdownState(container);
        input.blur();
    }
}

// Global click listener to close dropdowns when clicking outside
document.addEventListener('click', function (event) {
    if (!event.target.closest('.searchable-dropdown')) {
        document.querySelectorAll('.dropdown-list').forEach(list => {
            if (list.classList.contains('directory-autocomplete-dropdown') && list.parentElement && list.parentElement.contains(event.target)) {
                return;
            }
            list.style.display = 'none';
        });
        document.querySelectorAll('.searchable-dropdown.active').forEach(c => {
            cleanupDropdownState(c);
        });
    }
});

// Shared Directory Autocomplete and Autofill Integration (Customers & Suppliers)
const _dirSearchDebounceTimers = { customer: null, supplier: null };

const DIRECTORY_AUTOCOMPLETE_CONFIG = {
    customer: {
        endpoint: '/customers/search',
        cache: _customerSearchCache,
        emptyText: 'No matching customers in directory',
        applyFn: 'applyCustomerSelection',
        errorLabel: 'Customer'
    },
    supplier: {
        endpoint: '/suppliers/search',
        cache: _supplierSearchCache,
        emptyText: 'No matching suppliers in directory',
        applyFn: 'applySupplierSelection',
        errorLabel: 'Supplier'
    }
};

function escapeCustHtml(str) {
    if (!str) return '';
    return String(str)
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;')
        .replace(/'/g, '&#39;');
}

function getOrCreateDirectoryDropdown(parent) {
    let dropdown = parent.querySelector('.directory-autocomplete-dropdown, .customer-autocomplete-dropdown, .dropdown-list');
    if (!dropdown) {
        dropdown = document.createElement('div');
        dropdown.className = 'dropdown-list directory-autocomplete-dropdown customer-autocomplete-dropdown';
        dropdown.style.cssText = 'display: none; position: absolute; top: calc(100% + 4px); left: 0; right: 0; z-index: 1050; max-height: 220px; overflow-y: auto; background: var(--bg-surface, #fff); border: 1px solid var(--border-color); border-radius: var(--radius-md, 8px); box-shadow: 0 10px 15px -3px rgba(0,0,0,0.1), 0 4px 6px -4px rgba(0,0,0,0.1);';
        parent.appendChild(dropdown);
    }
    return dropdown;
}

function handleDirectoryAutocomplete(kind, inputEl, tinInputId, addressInputId, contactInputId, termsSelectId) {
    const cfg = DIRECTORY_AUTOCOMPLETE_CONFIG[kind];
    if (!cfg || !inputEl) return;
    if (inputEl._suppressAutocomplete) {
        inputEl._suppressAutocomplete = false;
        return;
    }
    const query = inputEl.value.trim();
    const parent = inputEl.parentElement;
    if (!parent) return;
    const dropdown = getOrCreateDirectoryDropdown(parent);

    const renderResults = (records) => {
        if (!Array.isArray(records) || records.length === 0) {
            dropdown.innerHTML = `<div style="padding: 0.5rem 0.75rem; font-size: 0.8125rem; color: var(--text-muted);">${cfg.emptyText}</div>`;
            dropdown.style.display = 'block';
            return;
        }

        dropdown.innerHTML = records.map((rec, idx) => {
            const rName = rec.name || rec.Name || '';
            const rTin = rec.tin_no || rec.TINNo || '';
            const rAddr = rec.address || rec.Address || '';
            const rContact = rec.contact_person || rec.ContactPerson || '';
            const rTerms = rec.payment_terms || rec.PaymentTerms || '';
            return `
            <div class="dropdown-item ${idx === 0 ? 'active' : ''}" 
                 style="padding: 0.5rem 0.75rem; cursor: pointer; border-bottom: 1px solid var(--border-color, #eee);"
                 data-name="${escapeCustHtml(rName)}"
                 data-tin="${escapeCustHtml(rTin)}"
                 data-address="${escapeCustHtml(rAddr)}"
                 data-contact="${escapeCustHtml(rContact)}"
                 data-terms="${escapeCustHtml(rTerms)}"
                 onmousedown="event.preventDefault(); ${cfg.applyFn}(this, '${inputEl.id}', '${tinInputId || ''}', '${addressInputId || ''}', '${contactInputId || ''}', '${termsSelectId || ''}')">
                <div style="font-weight: 600; font-size: 0.8125rem; color: var(--text-main);">${escapeCustHtml(rName)}</div>
                ${rTin ? `<div style="font-size: 0.75rem; color: var(--text-muted); margin-top: 2px;">TIN: ${escapeCustHtml(rTin)}</div>` : ''}
            </div>
        `;
        }).join('');
        dropdown.style.display = 'block';
    };

    if (cfg.cache.has(query)) {
        renderResults(cfg.cache.get(query));
        return;
    }

    clearTimeout(_dirSearchDebounceTimers[kind]);
    _dirSearchDebounceTimers[kind] = setTimeout(() => {
        fetch(cfg.endpoint + '?q=' + encodeURIComponent(query) + '&limit=20&format=json', {
            headers: { 'Accept': 'application/json' }
        })
            .then(res => {
                if (!res.ok || res.redirected || (res.url && res.url.includes('/login'))) return null;
                return res.json();
            })
            .then(data => {
                if (Array.isArray(data)) {
                    if (cfg.cache.size >= 100) {
                        const firstKey = cfg.cache.keys().next().value;
                        cfg.cache.delete(firstKey);
                    }
                    cfg.cache.set(query, data);
                    if (inputEl.value.trim() === query) {
                        renderResults(data);
                    }
                }
            })
            .catch(err => console.error(cfg.errorLabel + ' search error:', err));
    }, 80);
}

function handleDirectoryKeydown(kind, event, inputEl, tinInputId, addressInputId, contactInputId, termsSelectId) {
    const parent = inputEl && inputEl.parentElement;
    if (!parent) return;
    const dropdown = parent.querySelector('.directory-autocomplete-dropdown, .customer-autocomplete-dropdown, .dropdown-list');
    if (!dropdown || dropdown.style.display === 'none') return;

    const items = Array.from(dropdown.querySelectorAll('.dropdown-item'));
    if (items.length === 0) return;

    let activeIdx = items.findIndex(el => el.classList.contains('active'));

    if (event.key === 'ArrowDown') {
        event.preventDefault();
        if (activeIdx >= 0) items[activeIdx].classList.remove('active');
        activeIdx = (activeIdx + 1) % items.length;
        items[activeIdx].classList.add('active');
        items[activeIdx].scrollIntoView({ block: 'nearest' });
    } else if (event.key === 'ArrowUp') {
        event.preventDefault();
        if (activeIdx >= 0) items[activeIdx].classList.remove('active');
        activeIdx = (activeIdx - 1 + items.length) % items.length;
        items[activeIdx].classList.add('active');
        items[activeIdx].scrollIntoView({ block: 'nearest' });
    } else if (event.key === 'Enter') {
        event.preventDefault();
        if (activeIdx >= 0 && items[activeIdx]) {
            applyDirectorySelection(items[activeIdx], inputEl.id, tinInputId, addressInputId, contactInputId, termsSelectId);
        }
    } else if (event.key === 'Escape') {
        dropdown.style.display = 'none';
    }
}

function applyDirectorySelection(itemEl, nameInputId, tinInputId, addressInputId, contactInputId, termsSelectId) {
    clearTimeout(_dirSearchDebounceTimers.customer);
    clearTimeout(_dirSearchDebounceTimers.supplier);

    const dropdown = itemEl.closest('.dropdown-list');
    if (dropdown) dropdown.style.display = 'none';

    const name = itemEl.getAttribute('data-name') || '';
    const tin = itemEl.getAttribute('data-tin') || '';
    const address = itemEl.getAttribute('data-address') || '';
    const contact = itemEl.getAttribute('data-contact') || '';
    const terms = itemEl.getAttribute('data-terms') || '';

    if (nameInputId) {
        const nameEl = document.getElementById(nameInputId);
        if (nameEl) {
            nameEl._suppressAutocomplete = true;
            nameEl.value = name;
            nameEl.dispatchEvent(new Event('input', { bubbles: true }));
            nameEl._suppressAutocomplete = false;
            nameEl.dispatchEvent(new Event('change', { bubbles: true }));
        }
    }
    if (tinInputId) {
        const tinEl = document.getElementById(tinInputId);
        if (tinEl) {
            tinEl.value = tin;
            tinEl.dispatchEvent(new Event('input', { bubbles: true }));
        }
    }
    if (addressInputId) {
        const addrEl = document.getElementById(addressInputId);
        if (addrEl) {
            addrEl.value = address;
            addrEl.dispatchEvent(new Event('input', { bubbles: true }));
        }
    }
    if (contactInputId) {
        const contEl = document.getElementById(contactInputId);
        if (contEl) {
            contEl.value = contact;
            contEl.dispatchEvent(new Event('input', { bubbles: true }));
        }
    }
    if (termsSelectId && terms) {
        const termsEl = document.getElementById(termsSelectId);
        if (termsEl) {
            for (let opt of termsEl.options) {
                if (opt.value.toLowerCase().includes(terms.toLowerCase()) || terms.toLowerCase().includes(opt.value.toLowerCase())) {
                    termsEl.value = opt.value;
                    termsEl.dispatchEvent(new Event('change', { bubbles: true }));
                    break;
                }
            }
        }
    }
}

function handleCustomerAutocomplete(inputEl, tinInputId, addressInputId, contactInputId, termsSelectId) {
    handleDirectoryAutocomplete('customer', inputEl, tinInputId, addressInputId, contactInputId, termsSelectId);
}
function handleCustomerKeydown(event, inputEl, tinInputId, addressInputId, contactInputId, termsSelectId) {
    handleDirectoryKeydown('customer', event, inputEl, tinInputId, addressInputId, contactInputId, termsSelectId);
}
function applyCustomerSelection(itemEl, nameInputId, tinInputId, addressInputId, contactInputId, termsSelectId) {
    applyDirectorySelection(itemEl, nameInputId, tinInputId, addressInputId, contactInputId, termsSelectId);
}

function handleSupplierAutocomplete(inputEl, tinInputId, addressInputId, contactInputId, termsSelectId) {
    handleDirectoryAutocomplete('supplier', inputEl, tinInputId, addressInputId, contactInputId, termsSelectId);
}
function handleSupplierKeydown(event, inputEl, tinInputId, addressInputId, contactInputId, termsSelectId) {
    handleDirectoryKeydown('supplier', event, inputEl, tinInputId, addressInputId, contactInputId, termsSelectId);
}
function applySupplierSelection(itemEl, nameInputId, tinInputId, addressInputId, contactInputId, termsSelectId) {
    applyDirectorySelection(itemEl, nameInputId, tinInputId, addressInputId, contactInputId, termsSelectId);
}

window.handleCustomerAutocomplete = handleCustomerAutocomplete;
window.handleCustomerKeydown = handleCustomerKeydown;
window.applyCustomerSelection = applyCustomerSelection;
window.handleSupplierAutocomplete = handleSupplierAutocomplete;
window.handleSupplierKeydown = handleSupplierKeydown;
window.applySupplierSelection = applySupplierSelection;

window.addEventListener('scroll', function (evt) {
    if (evt && evt.target && evt.target.classList && evt.target.classList.contains('dropdown-list')) {
        return;
    }
    if (_ddScrollRaf) return;
    _ddScrollRaf = requestAnimationFrame(function () {
        _ddScrollRaf = null;
        const activeInput = document.activeElement;
        if (activeInput && activeInput.classList && activeInput.classList.contains('dropdown-search')) {
            updateDropdownPosition(activeInput);
        }
    });
}, true);

window.addEventListener('resize', function () {
    if (_ddScrollRaf) return;
    _ddScrollRaf = requestAnimationFrame(function () {
        _ddScrollRaf = null;
        const activeInput = document.activeElement;
        if (activeInput && activeInput.classList && activeInput.classList.contains('dropdown-search')) {
            updateDropdownPosition(activeInput);
        }
    });
});

// Global keydown handler for Enter key behavior:
// 1. On filter inputs/bars, pressing Enter applies the filter.
// 2. When adding items in receiving, adjustments, or sales, pressing Enter adds another item line.
document.addEventListener('keydown', function (e) {
    if (e.key !== 'Enter') return;
    const target = e.target;
    if (!target || !['INPUT', 'SELECT', 'TEXTAREA'].includes(target.tagName)) return;

    // If a searchable dropdown list is currently open/visible, let handleDropdownKeydown handle Enter
    const dropdown = target.closest('.searchable-dropdown');
    if (dropdown) {
        const list = dropdown.querySelector('.dropdown-list');
        if (list && list.style.display !== 'none' && list.style.display !== '') {
            return;
        }
    }

    // Check if we are inside an item addition form or item row
    const itemForm = target.closest('form[hx-post*="/receiving/add"], form[hx-post*="/adjustments/add"], form[hx-post*="/sales/add"]');
    const isItemTable = target.closest('#receiving-items-tbody, #adjustment-items-tbody, #sales-items-tbody');

    // 1. FILTER BAR / FILTER INPUTS -> Apply filter
    const filterContainer = target.closest('.search-filter-bar, form[id*="filter"], form[onsubmit*="return false"]');
    const isFilterInput = filterContainer || target.name === 'search' || (target.name && target.name.includes('filter')) || target.hasAttribute('data-filter');

    if (isFilterInput && !itemForm && !isItemTable) {
        e.preventDefault();
        const container = filterContainer || target.closest('form, div') || target.parentElement;
        if (container) {
            const hxTarget = target.hasAttribute('hx-get') ? target : (container.querySelector('[hx-get]') || target);
            if (window.htmx && hxTarget && hxTarget.hasAttribute('hx-get')) {
                htmx.trigger(hxTarget, 'search');
                htmx.trigger(hxTarget, 'change');
                htmx.trigger(hxTarget, 'keyup');
            } else if (target.form && target.form.onsubmit !== false) {
                target.form.submit();
            }
        }
        return;
    }

    // 2. ADDING ITEMS IN RECEIVING, ADJUSTMENTS, OR SALES -> Enter navigates or adds a row
    if (itemForm || isItemTable) {
        e.preventDefault();
        const itemRow = target.closest('#receiving-items-tbody tr, #adjustment-items-tbody tr, #sales-items-tbody tr, .item-grid-row');
        if (itemRow) {
            const inputs = Array.from(itemRow.querySelectorAll('input:not([type="hidden"]):not([readonly]):not([disabled]), select:not([readonly]):not([disabled])'));
            const index = inputs.indexOf(target);
            if (index !== -1) {
                if (index < inputs.length - 1) {
                    // Go to the next input in the current row
                    const nextInput = inputs[index + 1];
                    nextInput.focus();
                    if (nextInput.select && nextInput.type === 'text') {
                        nextInput.select();
                    }
                } else {
                    // We are at the last input, add a new itemline
                    const parent = itemForm || target.closest('.card, form, div');
                    if (parent) {
                        const addRowBtn = parent.querySelector('button[hx-get*="new-row"], button[onclick*="addScanRow"], button[onclick*="addRow"]') ||
                            Array.from(parent.querySelectorAll('button')).find(btn => btn.textContent.includes('Add Item Row') || btn.textContent.includes('Add Row'));
                        if (addRowBtn) {
                            const isHtmx = addRowBtn.hasAttribute('hx-get') || addRowBtn.hasAttribute('hx-post');
                            const tbody = parent.querySelector('tbody, #sales-items-tbody, #receiving-items-tbody, #adjustment-items-tbody, .item-grid-container > div');
                            if (isHtmx && tbody) {
                                const handleSwap = function () {
                                    tbody.removeEventListener('htmx:afterSwap', handleSwap);
                                    setTimeout(() => {
                                        if (tbody.lastElementChild) {
                                            const newInput = tbody.lastElementChild.querySelector('.dropdown-search, input:not([type="hidden"]), select');
                                            if (newInput) {
                                                newInput.focus();
                                                if (newInput.select && newInput.type === 'text') newInput.select();
                                            }
                                        }
                                    }, 50);
                                };
                                tbody.addEventListener('htmx:afterSwap', handleSwap);
                                // Fallback timeout in case of error
                                setTimeout(() => {
                                    tbody.removeEventListener('htmx:afterSwap', handleSwap);
                                }, 2000);
                            }

                            addRowBtn.click();

                            if (!isHtmx && tbody) {
                                setTimeout(() => {
                                    if (tbody.lastElementChild) {
                                        const newInput = tbody.lastElementChild.querySelector('.dropdown-search, input:not([type="hidden"]), select');
                                        if (newInput) {
                                            newInput.focus();
                                            if (newInput.select && newInput.type === 'text') newInput.select();
                                        }
                                    }
                                }, 50);
                            }
                        }
                    }
                }
            }
        }
        return;
    }
});

// Global shadcn/ui Alert Dialog Handler
window.showShadcnAlertDialog = function (options) {
    return new Promise((resolve) => {
        const dialog = document.getElementById('shadcn-alert-dialog');
        const titleEl = document.getElementById('shadcn-alert-dialog-title');
        const descEl = document.getElementById('shadcn-alert-dialog-description');
        const cancelBtn = document.getElementById('shadcn-alert-dialog-cancel');
        const actionBtn = document.getElementById('shadcn-alert-dialog-action');

        if (!dialog || !titleEl || !descEl || !cancelBtn || !actionBtn) {
            if (options.isConfirm) {
                const res = window.nativeConfirm ? window.nativeConfirm(options.description) : confirm(options.description);
                if (options.onConfirm && res) options.onConfirm();
                if (options.onCancel && !res) options.onCancel();
                resolve(res);
            } else {
                window.nativeAlert ? window.nativeAlert(options.description) : alert(options.description);
                if (options.onAction) options.onAction();
                resolve(true);
            }
            return;
        }

        titleEl.textContent = options.title || (options.isConfirm ? 'Are you sure?' : 'Alert');
        descEl.textContent = options.description || '';

        if (options.isConfirm || options.showCancel) {
            cancelBtn.style.display = 'inline-flex';
            cancelBtn.textContent = options.cancelText || 'Cancel';
        } else {
            cancelBtn.style.display = 'none';
        }

        actionBtn.textContent = options.actionText || options.confirmText || (options.isConfirm ? 'Continue' : 'OK');

        const isDestructive = options.isDestructive ||
            (options.description && (options.description.toLowerCase().includes('delete') || options.description.toLowerCase().includes('remove')));

        actionBtn.className = isDestructive ? 'btn btn-danger' : 'btn btn-primary';

        function close(confirmed) {
            dialog.style.display = 'none';
            cleanup();
            if (confirmed) {
                if (options.onConfirm) options.onConfirm();
                if (options.onAction) options.onAction();
                resolve(true);
            } else {
                if (options.onCancel) options.onCancel();
                resolve(false);
            }
        }

        function handleCancel() { close(false); }
        function handleAction() { close(true); }
        function handleKeydown(e) {
            if (e.key === 'Escape') {
                e.preventDefault();
                close(false);
            } else if (e.key === 'Enter') {
                e.preventDefault();
                close(true);
            }
        }
        function handleBackdropClick(e) {
            if (e.target === dialog) {
                close(false);
            }
        }

        function cleanup() {
            cancelBtn.removeEventListener('click', handleCancel);
            actionBtn.removeEventListener('click', handleAction);
            document.removeEventListener('keydown', handleKeydown);
            dialog.removeEventListener('click', handleBackdropClick);
        }

        cancelBtn.addEventListener('click', handleCancel);
        actionBtn.addEventListener('click', handleAction);
        document.addEventListener('keydown', handleKeydown);
        dialog.addEventListener('click', handleBackdropClick);

        dialog.style.display = 'flex';
        actionBtn.focus();
    });
};

// Intercept HTMX hx-confirm event
document.addEventListener('htmx:confirm', function (evt) {
    const question = evt.detail.question;
    // Only intercept when there's an actual hx-confirm question; otherwise let HTMX proceed normally
    if (!question) return;
    evt.preventDefault();
    showShadcnAlertDialog({
        title: 'Are you sure?',
        description: question,
        isConfirm: true,
        confirmText: 'Continue',
        cancelText: 'Cancel',
        isDestructive: question.toLowerCase().includes('delete') || question.toLowerCase().includes('remove'),
        onConfirm: function () {
            evt.detail.issueRequest(true);
        }
    });
});

// Override standard window.alert
if (!window.nativeAlert) {
    window.nativeAlert = window.alert;
}
window.alert = function (message) {
    showShadcnAlertDialog({
        title: 'Alert',
        description: message,
        isConfirm: false,
        actionText: 'OK'
    });
};

// Expose async confirm dialog helper while leaving window.confirm synchronous
if (!window.nativeConfirm) {
    window.nativeConfirm = window.confirm;
}
window.confirmAsync = function (message, title) {
    return showShadcnAlertDialog({
        title: title || 'Confirm Action',
        description: message,
        isConfirm: true,
        confirmText: 'Confirm',
        cancelText: 'Cancel'
    });
};


// =========================================================================
// Listviews v8.0: Search Clear Button & Filter Reset Helpers
// =========================================================================
function syncListSearchClearButtons() {
    document.querySelectorAll('.listview-search-wrap').forEach(wrap => {
        const input = wrap.querySelector('input');
        const btn = wrap.querySelector('.listview-search-clear');
        if (input && btn) {
            btn.classList.toggle('visible', input.value.trim().length > 0);
        }
    });
}

document.addEventListener('input', function (e) {
    const wrap = e.target && e.target.closest ? e.target.closest('.listview-search-wrap') : null;
    if (!wrap) return;
    const btn = wrap.querySelector('.listview-search-clear');
    if (btn) {
        btn.classList.toggle('visible', e.target.value.trim().length > 0);
    }
});

document.body.addEventListener('htmx:afterSwap', syncListSearchClearButtons);
if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', syncListSearchClearButtons);
} else {
    syncListSearchClearButtons();
}

window.clearListSearch = function (btn) {
    const wrap = btn ? btn.closest('.listview-search-wrap') : null;
    if (!wrap) return;
    const input = wrap.querySelector('input');
    if (!input) return;
    input.value = '';
    btn.classList.remove('visible');
    input.focus();
    if (window.htmx) {
        window.htmx.trigger(input, 'search');
    } else {
        input.dispatchEvent(new Event('input', { bubbles: true }));
    }
};

window.resetListFilters = function (el) {
    const scope = el ? (el.closest('form') || el.closest('.search-filter-bar') || document.querySelector('.search-filter-bar')) : null;
    if (!scope) return;
    scope.querySelectorAll('input[type="text"], input[type="search"], input[type="date"]').forEach(inp => {
        inp.value = '';
    });
    scope.querySelectorAll('select').forEach(sel => {
        if (sel.options.length > 0) sel.selectedIndex = 0;
    });
    syncListSearchClearButtons();
    updateMobileFilterBadges();
    const triggerEl = scope.querySelector('input[name="search"]') || scope.querySelector('select');
    if (triggerEl && window.htmx) {
        window.htmx.trigger(triggerEl, triggerEl.tagName === 'SELECT' ? 'change' : 'search');
    }
};

window.toggleMobileFilters = function (btn) {
    if (!btn) return;
    const bar = btn.closest('.search-filter-bar');
    if (!bar) return;
    const group = bar.querySelector('.filter-collapsible-group');
    if (!group) return;
    const isOpen = group.classList.toggle('is-open');
    btn.setAttribute('aria-expanded', isOpen ? 'true' : 'false');
};

window.updateMobileFilterBadges = function () {
    document.querySelectorAll('.search-filter-bar').forEach(bar => {
        const group = bar.querySelector('.filter-collapsible-group');
        const btn = bar.querySelector('.mobile-filter-toggle-btn');
        if (!group || !btn) return;

        let activeCount = 0;
        group.querySelectorAll('select').forEach(sel => {
            const name = sel.getAttribute('name') || '';
            if (name === 'limit' || name === 'sort') return;
            const val = sel.value || '';
            if (val !== '' && val !== 'all' && val !== '0' && val !== 'custom') {
                activeCount++;
            }
        });
        group.querySelectorAll('input[type="date"]').forEach(inp => {
            const item = inp.closest('.filter-item');
            if (item && item.style.display === 'none') return;
            if ((inp.value || '').trim() !== '') {
                activeCount++;
            }
        });

        const badge = btn.querySelector('.filter-active-badge');
        if (badge) {
            badge.textContent = activeCount > 0 ? String(activeCount) : '';
            badge.setAttribute('data-count', String(activeCount));
        }
        btn.classList.toggle('is-active', activeCount > 0);
    });
};

document.addEventListener('change', function (e) {
    if (e.target && e.target.closest('.filter-collapsible-group')) {
        window.updateMobileFilterBadges();
    }
});
document.addEventListener('DOMContentLoaded', window.updateMobileFilterBadges);
document.body.addEventListener('htmx:afterSwap', window.updateMobileFilterBadges);

window.formatMoney = function (val) {
    const n = Number(val) || 0;
    return n.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
};

window.exportReport = function (exportBaseUrl, format, formId) {
    const form = document.getElementById(formId || 'report-filter-form');
    const params = new URLSearchParams();
    if (form) {
        const fd = new FormData(form);
        for (const [k, v] of fd.entries()) {
            const val = String(v || '').trim();
            if (val !== '') {
                params.append(k, val);
            }
        }
    }
    params.set('format', format);
    window.location.href = exportBaseUrl + '?' + params.toString();
};

window.applyReportDatePreset = function (selectEl) {
    if (!selectEl) return;
    const preset = selectEl.value;
    const form = selectEl.closest('form');
    if (!form) return;
    const startInput = form.querySelector('input[name="start_date"]');
    const endInput = form.querySelector('input[name="end_date"]');
    if (!startInput || !endInput) return;

    const fmt = (d) => {
        const y = d.getFullYear();
        const m = String(d.getMonth() + 1).padStart(2, '0');
        const day = String(d.getDate()).padStart(2, '0');
        return `${y}-${m}-${day}`;
    };

    const now = new Date();
    const today = new Date(now.getFullYear(), now.getMonth(), now.getDate());

    if (preset === 'all') {
        startInput.value = '';
        endInput.value = '';
    } else if (preset === 'today') {
        startInput.value = fmt(today);
        endInput.value = fmt(today);
    } else if (preset === 'this_week') {
        const day = today.getDay() || 7;
        const start = new Date(today);
        start.setDate(today.getDate() - (day - 1));
        startInput.value = fmt(start);
        endInput.value = fmt(today);
    } else if (preset === 'this_month') {
        startInput.value = fmt(new Date(today.getFullYear(), today.getMonth(), 1));
        endInput.value = fmt(today);
    } else if (preset === 'last_month') {
        const firstThis = new Date(today.getFullYear(), today.getMonth(), 1);
        const lastPrev = new Date(firstThis.getTime() - 86400000);
        const firstPrev = new Date(lastPrev.getFullYear(), lastPrev.getMonth(), 1);
        startInput.value = fmt(firstPrev);
        endInput.value = fmt(lastPrev);
    } else if (preset === 'this_quarter') {
        const qMonth = Math.floor(today.getMonth() / 3) * 3;
        startInput.value = fmt(new Date(today.getFullYear(), qMonth, 1));
        endInput.value = fmt(today);
    } else if (preset === 'this_year') {
        startInput.value = fmt(new Date(today.getFullYear(), 0, 1));
        endInput.value = fmt(today);
    }
};

window.resetReportFilters = function (formId, reportPath) {
    const form = document.getElementById(formId || 'report-filter-form');
    if (form) {
        form.reset();
        form.querySelectorAll('input[type="text"], input[type="date"]').forEach(inp => { inp.value = ''; });
        form.querySelectorAll('input[type="checkbox"][name="doc_type"]').forEach(cb => { cb.checked = false; });
        const dtLabel = document.getElementById('report-doc-type-label');
        if (dtLabel) dtLabel.textContent = 'All Doc Types';
        const hasAnomalyType = !!form.querySelector('select[name="anomaly_type"]');
        form.querySelectorAll('select').forEach(sel => {
            if (sel.name === 'doc_status') sel.value = 'active_posted';
            else if (sel.name === 'anomaly_type') sel.value = 'mismatch_and_missing_pl';
            else if (sel.name === 'group_by') sel.value = 'month';
            else if (sel.name === 'sort') sel.value = hasAnomalyType ? 'variance_total_desc' : 'date_desc';
            else if (sel.name === 'limit') sel.value = '100';
            else sel.value = 'all';
        });
    }
    window.updateMobileFilterBadges();
    if (window.htmx) {
        htmx.ajax('GET', reportPath, { target: '#report-results', source: form });
    }
};

window.toggleReportDocTypeMenu = function (event) {
    if (event) {
        event.preventDefault();
        event.stopPropagation();
    }
    const menu = document.getElementById('report-doc-type-menu');
    const btn = document.getElementById('report-doc-type-btn');
    if (!menu) return;
    const isOpen = menu.classList.toggle('show');
    if (btn) btn.setAttribute('aria-expanded', isOpen ? 'true' : 'false');
};

window.updateReportDocTypeLabel = function (el) {
    const form = el ? el.closest('form') : document.getElementById('report-filter-form');
    const label = document.getElementById('report-doc-type-label');
    if (!form || !label) return;
    const checked = Array.from(form.querySelectorAll('input[type="checkbox"][name="doc_type"]:checked')).map(cb => cb.value);
    label.textContent = checked.length > 0 ? checked.join(', ') : 'All Doc Types';
};

document.addEventListener('click', function (e) {
    const container = document.getElementById('report-doc-type-dropdown');
    const menu = document.getElementById('report-doc-type-menu');
    const btn = document.getElementById('report-doc-type-btn');
    if (container && menu && menu.classList.contains('show') && !container.contains(e.target)) {
        menu.classList.remove('show');
        if (btn) btn.setAttribute('aria-expanded', 'false');
    }
});

window.initReportTableScrollbars = function () {
    const containers = document.querySelectorAll('#report-results .report-table-container');
    containers.forEach(tc => {
        const isPrimaryTable = tc.parentElement && tc.parentElement.id === 'report-results';
        if (isPrimaryTable) {
            const rect = tc.getBoundingClientRect();
            if (rect.top > 0 && window.innerHeight > 0) {
                const available = Math.max(260, Math.floor(window.innerHeight - rect.top - 24));
                tc.style.maxHeight = available + 'px';
            }
        }

        const prev = tc.previousElementSibling;
        const hasOverflow = tc.scrollWidth > tc.clientWidth + 2;
        if (!hasOverflow) {
            if (prev && prev.classList.contains('report-hscroll-top')) {
                prev.remove();
            }
            return;
        }

        let topBar = (prev && prev.classList.contains('report-hscroll-top')) ? prev : null;
        if (!topBar) {
            topBar = document.createElement('div');
            topBar.className = 'report-hscroll-top';
            topBar.setAttribute('aria-hidden', 'true');
            const spacer = document.createElement('div');
            spacer.className = 'report-hscroll-top-spacer';
            topBar.appendChild(spacer);
            tc.parentNode.insertBefore(topBar, tc);

            let syncingTop = false;
            let syncingBottom = false;
            topBar.addEventListener('scroll', function () {
                if (syncingBottom) return;
                syncingTop = true;
                tc.scrollLeft = topBar.scrollLeft;
                requestAnimationFrame(() => { syncingTop = false; });
            });
            tc.addEventListener('scroll', function () {
                if (syncingTop) return;
                syncingBottom = true;
                topBar.scrollLeft = tc.scrollLeft;
                requestAnimationFrame(() => { syncingBottom = false; });
            });
        }
        const spacer = topBar.firstElementChild;
        if (spacer) {
            spacer.style.width = tc.scrollWidth + 'px';
        }
        topBar.scrollLeft = tc.scrollLeft;
    });
};

document.addEventListener('DOMContentLoaded', window.initReportTableScrollbars);
document.body.addEventListener('htmx:afterSettle', window.initReportTableScrollbars);
window.addEventListener('resize', window.initReportTableScrollbars);

window.toggleReportReceiptRows = function (btn, groupKey) {
    const rows = document.querySelectorAll('.report-receipt-child-' + groupKey);
    const expanded = btn.getAttribute('aria-expanded') === 'true';
    rows.forEach(r => {
        r.style.display = expanded ? 'none' : 'table-row';
    });
    btn.setAttribute('aria-expanded', expanded ? 'false' : 'true');
    btn.textContent = expanded ? '+' : '−';
};
