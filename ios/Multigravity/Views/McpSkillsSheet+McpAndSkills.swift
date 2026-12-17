import SwiftUI

extension McpSkillsSheet {
    // MARK: - MCP Servers Section
    
    var filteredMcpServers: [McpServerState] {
        let q = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if q.isEmpty { return mcpServers }
        return mcpServers.filter { server in
            server.spec.serverName.lowercased().contains(q) ||
            (server.spec.pluginName?.lowercased().contains(q) == true) ||
            (server.spec.serverUrl?.lowercased().contains(q) == true) ||
            (server.primaryErrorText?.lowercased().contains(q) == true) ||
            (server.serverInfo?.name?.lowercased().contains(q) == true) ||
            (server.instructions?.lowercased().contains(q) == true) ||
            (server.tools?.contains { tool in
                tool.name.lowercased().contains(q) || (tool.description?.lowercased().contains(q) == true)
            } == true)
        }
    }

    func mcpBadgeColor(for kind: McpServerState.HealthKind) -> Color {
        switch kind {
        case .ready: return .green
        case .pending: return .indigo
        case .needsAuth, .error: return .orange
        case .disabled, .disabledByAdmin: return .secondary
        }
    }

    @ViewBuilder
    var mcpServersSection: some View {
        if filteredMcpServers.isEmpty {
            Section {
                VStack(spacing: 8) {
                    Image(systemName: "magnifyingglass")
                        .font(.system(size: 32))
                        .foregroundColor(.secondary)
                    Text("未找到匹配的 MCP 服务或工具")
                        .font(.system(size: 14))
                        .foregroundColor(.secondary)
                }
                .frame(maxWidth: .infinity)
                .padding(.vertical, 24)
            }
        } else {
            ForEach(filteredMcpServers) { server in
                let badgeColor = mcpBadgeColor(for: server.healthKind)
                let isErrExpanded = expandedErrorServerNames.contains(server.spec.serverName)
                Section {
                    // Server summary row
                    VStack(alignment: .leading, spacing: 6) {
                        HStack(alignment: .center, spacing: 8) {
                            Text(server.spec.serverName)
                                .font(.system(size: 16, weight: .bold))
                                .foregroundColor(.primary)
                                .lineLimit(2)
                                .fixedSize(horizontal: false, vertical: true)
                            
                            if let ver = server.serverInfo?.version, !ver.isEmpty {
                                Text("v\(ver)")
                                    .font(.system(size: 11, design: .monospaced))
                                    .lineLimit(1)
                                    .fixedSize(horizontal: true, vertical: false)
                                    .padding(.horizontal, 5)
                                    .padding(.vertical, 1.5)
                                    .background(Color(.secondarySystemBackground))
                                    .clipShape(RoundedRectangle(cornerRadius: 4))
                                    .foregroundColor(.secondary)
                            }
                            
                            Spacer(minLength: 4)
                            
                            HStack(spacing: 4) {
                                Circle()
                                    .fill(badgeColor)
                                    .frame(width: 7, height: 7)
                                Text(server.statusTitle)
                                    .font(.system(size: 11.5, weight: .medium))
                                    .lineLimit(1)
                                    .foregroundColor(badgeColor)
                            }
                            .fixedSize(horizontal: true, vertical: false)
                            .layoutPriority(1)
                            .padding(.horizontal, 7)
                            .padding(.vertical, 3)
                            .background(badgeColor.opacity(0.12))
                            .clipShape(Capsule())

                            if server.canToggle {
                                Toggle("", isOn: Binding(
                                    get: { !server.isDisabled },
                                    set: { nextEnabled in
                                        toggleMcp(server.spec.serverName, enabled: nextEnabled)
                                    }
                                ))
                                .labelsHidden()
                                .scaleEffect(0.85)
                                .disabled(togglingMcpNames.contains(server.spec.serverName))
                            }
                        }
                        
                        if let instructions = server.instructions, !instructions.isEmpty {
                            Text(instructions)
                                .font(.system(size: 13))
                                .foregroundColor(.secondary)
                                .lineLimit(2)
                        }

                        if let plugin = server.spec.pluginName?.trimmingCharacters(in: .whitespacesAndNewlines), !plugin.isEmpty {
                            let endpointSuffix = server.spec.displayEndpoint.map { " · \($0)" } ?? ""
                            Text("\(String(localized: "插件")) · \(plugin)\(endpointSuffix)")
                                .font(.system(size: 11, design: .monospaced))
                                .foregroundColor(Color(.tertiaryLabel))
                                .lineLimit(1)
                                .truncationMode(.middle)
                        } else if let endpoint = server.spec.displayEndpoint, !endpoint.isEmpty {
                            Text(endpoint)
                                .font(.system(size: 11, design: .monospaced))
                                .foregroundColor(Color(.tertiaryLabel))
                                .lineLimit(1)
                                .truncationMode(.middle)
                        }

                        if let tools = server.tools, !tools.isEmpty,
                           !server.isDisabled, !server.isDisabledByAdmin,
                           let err = server.primaryErrorText, !err.isEmpty {
                            Text(err)
                                .font(.system(size: 12))
                                .foregroundColor(.orange)
                                .lineLimit(isErrExpanded ? nil : 2)
                                .onTapGesture {
                                    if isErrExpanded {
                                        expandedErrorServerNames.remove(server.spec.serverName)
                                    } else {
                                        expandedErrorServerNames.insert(server.spec.serverName)
                                    }
                                }
                        }
                    }
                    .padding(.vertical, 4)
                    .contextMenu {
                        if server.needsPluginSignIn == true || server.spec.isPluginManaged {
                            Button {
                                selectedTab = .plugins
                            } label: {
                                Label(server.needsPluginSignIn == true ? String(localized: "前往插件登录") : String(localized: "前往插件管理"), systemImage: "puzzlepiece.extension")
                            }
                        }
                        Button {
                            startMcpOAuthFlow(serverName: server.spec.serverName)
                        } label: {
                            Label("OAuth 授权 / 重连", systemImage: "key.fill")
                        }
                        Button(role: .destructive) {
                            disconnectMcpOAuthFlow(serverName: server.spec.serverName)
                        } label: {
                            Label("断开 OAuth", systemImage: "xmark.shield")
                        }
                    }
                    
                    // Tools list or status / diagnostic row
                    if let tools = server.tools, !tools.isEmpty {
                        DisclosureGroup(
                            isExpanded: Binding(
                                get: { expandedServerNames.contains(server.spec.serverName) || !searchText.isEmpty },
                                set: { expanded in
                                    if expanded {
                                        expandedServerNames.insert(server.spec.serverName)
                                    } else {
                                        expandedServerNames.remove(server.spec.serverName)
                                    }
                                }
                            )
                        ) {
                            ForEach(tools) { tool in
                                toolItemView(tool)
                            }
                        } label: {
                            HStack(spacing: 6) {
                                Image(systemName: "wrench.and.screwdriver.fill")
                                    .font(.system(size: 13))
                                    .foregroundColor(.indigo)
                                Text("可用工具清单 (\(tools.count))")
                                    .font(.system(size: 14, weight: .medium))
                                    .foregroundColor(.indigo)
                            }
                            .padding(.vertical, 2)
                        }
                    } else if server.isDisabledByAdmin {
                        Text("管理员策略已禁用此 MCP 服务")
                            .font(.system(size: 13))
                            .foregroundColor(.secondary)
                    } else if server.isDisabled {
                        Text("服务已停用")
                            .font(.system(size: 13))
                            .foregroundColor(.secondary)
                    } else if server.healthKind == .pending {
                        Text("正在连接服务并加载工具…")
                            .font(.system(size: 13))
                            .foregroundColor(.secondary)
                    } else if server.healthKind == .needsAuth || server.primaryErrorText != nil {
                        VStack(alignment: .leading, spacing: 8) {
                            let detailText: String = {
                                if let err = server.primaryErrorText, !err.isEmpty {
                                    return err
                                }
                                if server.needsPluginSignIn == true {
                                    return String(localized: "需要插件账号登录后才能加载工具")
                                }
                                return String(localized: "需要完成 OAuth 授权后才能加载工具")
                            }()
                            Text(detailText)
                                .font(.system(size: 12.5))
                                .foregroundColor(.orange)
                                .lineLimit(isErrExpanded ? nil : 3)
                                .fixedSize(horizontal: false, vertical: true)
                                .onTapGesture {
                                    if isErrExpanded {
                                        expandedErrorServerNames.remove(server.spec.serverName)
                                    } else {
                                        expandedErrorServerNames.insert(server.spec.serverName)
                                    }
                                }

                            if server.needsPluginSignIn == true {
                                Button {
                                    selectedTab = .plugins
                                } label: {
                                    Label("前往插件登录", systemImage: "person.badge.key.fill")
                                        .font(.system(size: 12.5, weight: .medium))
                                }
                                .buttonStyle(.bordered)
                                .controlSize(.small)
                                .tint(.indigo)
                            } else if let auth = server.authUrl?.trimmingCharacters(in: .whitespacesAndNewlines), !auth.isEmpty {
                                Button {
                                    startMcpOAuthFlow(serverName: server.spec.serverName)
                                } label: {
                                    Label("OAuth 授权", systemImage: "key.fill")
                                        .font(.system(size: 12.5, weight: .medium))
                                }
                                .buttonStyle(.bordered)
                                .controlSize(.small)
                                .tint(.indigo)
                            }
                        }
                        .padding(.vertical, 2)
                    } else {
                        Text("暂无注册工具")
                            .font(.system(size: 13))
                            .foregroundColor(.secondary)
                    }
                }
            }
        }
    }
    
    // MARK: - Tool Item View
    
    func toolItemView(_ tool: McpToolDefinition) -> some View {
        let isExpanded = expandedToolIds.contains(tool.id)
        let params = tool.parsedParameters
        
        return VStack(alignment: .leading, spacing: 6) {
            Button(action: {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                if isExpanded {
                    expandedToolIds.remove(tool.id)
                } else {
                    expandedToolIds.insert(tool.id)
                }
            }) {
                HStack(alignment: .top, spacing: 8) {
                    VStack(alignment: .leading, spacing: 3) {
                        HStack(spacing: 6) {
                            Text(tool.name)
                                .font(.system(size: 13.5, weight: .semibold, design: .monospaced))
                                .foregroundColor(.primary)
                            
                            if !params.isEmpty {
                                Text("\(params.count) 参数")
                                    .font(.system(size: 10, weight: .medium))
                                    .padding(.horizontal, 5)
                                    .padding(.vertical, 1)
                                    .background(Color.indigo.opacity(0.1))
                                    .foregroundColor(.indigo)
                                    .clipShape(Capsule())
                            }
                        }
                        
                        if let desc = tool.description, !desc.isEmpty {
                            Text(desc)
                                .font(.system(size: 12.5))
                                .foregroundColor(.secondary)
                                .lineLimit(isExpanded ? nil : 2)
                        }
                    }
                    
                    Spacer()
                    
                    Image(systemName: isExpanded ? "chevron.up" : "chevron.down")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundColor(Color(.tertiaryLabel))
                        .padding(.top, 4)
                }
            }
            .buttonStyle(.plain)
            
            // Expanded Parameters List
            if isExpanded {
                if params.isEmpty {
                    Text("无输入参数（直接调用）")
                        .font(.system(size: 12))
                        .foregroundColor(Color(.tertiaryLabel))
                        .padding(.leading, 8)
                        .padding(.vertical, 4)
                } else {
                    VStack(alignment: .leading, spacing: 6) {
                        Text("参数定义：")
                            .font(.system(size: 11.5, weight: .semibold))
                            .foregroundColor(.secondary)
                        
                        ForEach(params, id: \.name) { param in
                            HStack(alignment: .top, spacing: 6) {
                                Text(param.name)
                                    .font(.system(size: 12, weight: .medium, design: .monospaced))
                                    .foregroundColor(.primary)
                                
                                if param.isRequired {
                                    Text("必填")
                                        .font(.system(size: 9.5, weight: .bold))
                                        .padding(.horizontal, 4)
                                        .padding(.vertical, 0.5)
                                        .background(Color.red.opacity(0.12))
                                        .foregroundColor(.red)
                                        .clipShape(RoundedRectangle(cornerRadius: 3))
                                }
                                
                                Text("(\(param.type))")
                                    .font(.system(size: 11, design: .monospaced))
                                    .foregroundColor(.secondary)
                                
                                Spacer()
                                
                                if let def = param.defaultValue {
                                    Text("默认: \(def)")
                                        .font(.system(size: 10.5))
                                        .foregroundColor(Color(.tertiaryLabel))
                                }
                            }
                            
                            if !param.description.isEmpty {
                                Text(param.description)
                                    .font(.system(size: 11.5))
                                    .foregroundColor(.secondary)
                                    .padding(.leading, 8)
                            }
                            
                            Divider()
                                .opacity(0.5)
                        }
                    }
                    .padding(8)
                    .background(Color(.secondarySystemBackground).opacity(0.6))
                    .clipShape(RoundedRectangle(cornerRadius: 8))
                }
            }
        }
        .padding(.vertical, 4)
    }
    
    // MARK: - Skills Section
    
    var filteredSkills: [SkillInfo] {
        let q = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if q.isEmpty { return skills }
        return skills.filter {
            $0.name.lowercased().contains(q) ||
            ($0.description?.lowercased().contains(q) == true)
        }
    }
    
    @ViewBuilder
    var skillsSection: some View {
        Section {
            HStack {
                Label("Agent 记忆与规则库 (\(memories.count))", systemImage: "brain.head.profile")
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundColor(.indigo)
                Spacer()
                Button("+ 添加") {
                    editingMemory = nil
                    memScope = "memory"
                    memTitle = ""
                    memContent = ""
                    showMemoryEditor = true
                }
                .font(.system(size: 12.5, weight: .semibold))
                .buttonStyle(.bordered)
                .tint(.indigo)
            }
            if memories.isEmpty {
                Text("暂无全局或记忆条目，可点击「+ 添加」创建")
                    .font(.system(size: 12.5))
                    .foregroundColor(.secondary)
            } else {
                ForEach(memories) { item in
                    VStack(alignment: .leading, spacing: 4) {
                        HStack(spacing: 6) {
                            Text(item.scope)
                                .font(.system(size: 10, weight: .semibold))
                                .padding(.horizontal, 5)
                                .padding(.vertical, 2)
                                .background(Color.indigo.opacity(0.12))
                                .foregroundColor(.indigo)
                                .clipShape(Capsule())
                            Text(item.title)
                                .font(.system(size: 13.5, weight: .semibold))
                                .lineLimit(1)
                            Spacer()
                            if !item.isReadOnly {
                                Button("编辑") {
                                    editingMemory = item
                                    memScope = item.scope
                                    memTitle = item.title
                                    memContent = item.content
                                    showMemoryEditor = true
                                }
                                .font(.system(size: 11.5))
                                .buttonStyle(.borderless)
                                Button("删除", role: .destructive) {
                                    pendingDeleteMemory = item
                                }
                                .font(.system(size: 11.5))
                                .buttonStyle(.borderless)
                            }
                        }
                        if !item.content.isEmpty {
                            Text(item.content)
                                .font(.system(size: 12))
                                .foregroundColor(.secondary)
                                .lineLimit(3)
                        }
                    }
                    .padding(.vertical, 3)
                }
            }
        }

        if filteredSkills.isEmpty {
            Section {
                VStack(spacing: 8) {
                    Image(systemName: "sparkles")
                        .font(.system(size: 32))
                        .foregroundColor(.secondary)
                    Text("未找到匹配的技能")
                        .font(.system(size: 14))
                        .foregroundColor(.secondary)
                }
                .frame(maxWidth: .infinity)
                .padding(.vertical, 24)
            }
        } else {
            ForEach(filteredSkills) { skill in
                Section {
                    Button(action: {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        viewingSkill = skill
                    }) {
                        VStack(alignment: .leading, spacing: 6) {
                            HStack(alignment: .center, spacing: 8) {
                                Text(skill.name)
                                    .font(.system(size: 15, weight: .bold))
                                    .foregroundColor(.primary)
                                
                                Text(skill.locationCategory)
                                    .font(.system(size: 10.5, weight: .medium))
                                    .padding(.horizontal, 6)
                                    .padding(.vertical, 2)
                                    .background(skill.isBuiltin ? Color.gray.opacity(0.12) : Color.indigo.opacity(0.12))
                                    .foregroundColor(skill.isBuiltin ? .secondary : .indigo)
                                    .clipShape(Capsule())
                                
                                Spacer()
                                
                                Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                                    .font(.system(size: 12, weight: .semibold))
                                    .foregroundColor(Color(.tertiaryLabel))
                            }
                            
                            if let desc = skill.description, !desc.isEmpty {
                                Text(desc)
                                    .font(.system(size: 13))
                                    .foregroundColor(.secondary)
                                    .lineLimit(3)
                            }
                            
                            if let path = skill.path, !path.isEmpty {
                                Text(path)
                                    .font(.system(size: 10.5, design: .monospaced))
                                    .foregroundColor(Color(.tertiaryLabel))
                                    .lineLimit(1)
                                    .truncationMode(.middle)
                            }
                        }
                        .padding(.vertical, 4)
                    }
                    .buttonStyle(.plain)
                }
            }
        }
    }
    
    // MARK: - Skill Detail Sheet
    
    func skillDetailSheet(_ skill: SkillInfo) -> some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 14) {
                    VStack(alignment: .leading, spacing: 6) {
                        HStack(spacing: 8) {
                            Text(skill.name)
                                .font(.system(size: 20, weight: .bold))
                            
                            Text(skill.locationCategory)
                                .font(.system(size: 11, weight: .medium))
                                .padding(.horizontal, 6)
                                .padding(.vertical, 2)
                                .background(skill.isBuiltin ? Color.gray.opacity(0.12) : Color.indigo.opacity(0.12))
                                .foregroundColor(skill.isBuiltin ? .secondary : .indigo)
                                .clipShape(Capsule())
                        }
                        
                        if let path = skill.path {
                            Text(path)
                                .font(.system(size: 11, design: .monospaced))
                                .foregroundColor(.secondary)
                        }
                    }
                    
                    if let desc = skill.description, !desc.isEmpty {
                        VStack(alignment: .leading, spacing: 4) {
                            Text("概述")
                                .font(.system(size: 13, weight: .semibold))
                                .foregroundColor(.secondary)
                            Text(desc)
                                .font(.system(size: 14))
                                .foregroundColor(.primary)
                        }
                        .padding(12)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(Color(.secondarySystemBackground))
                        .clipShape(RoundedRectangle(cornerRadius: 10))
                    }
                    
                    if let content = skill.content, !content.isEmpty {
                        VStack(alignment: .leading, spacing: 6) {
                            Text("SKILL.md 规则指令")
                                .font(.system(size: 13, weight: .semibold))
                                .foregroundColor(.secondary)
                            
                            Text(content)
                                .font(.system(size: 12.5, design: .monospaced))
                                .foregroundColor(.primary)
                                .padding(12)
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .background(Color(.tertiarySystemBackground))
                                .clipShape(RoundedRectangle(cornerRadius: 10))
                        }
                    }
                }
                .padding(16)
            }
            .navigationTitle("技能详情")
            .navigationBarTitleDisplayMode(.inline)
        }
        .presentationDragIndicator(.visible)
    }
    
}
