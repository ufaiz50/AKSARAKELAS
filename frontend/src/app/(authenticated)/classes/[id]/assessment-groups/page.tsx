"use client";

import React, { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useParams } from "next/navigation";
import { api } from "@/lib/api/client";
import { auth } from "@/lib/auth";
import { useSchool } from "@/context/school-context";
import type { EntityId, ListResponse } from "@/types/api";
import { getEntityId } from "@/types/api";
import { Modal } from "@/components/ui/modal";
import { FieldError, FormField, getErrorMessage } from "@/components/ui/form-field";
import { useToast } from "@/components/ui/toast-provider";
import {
    CopyAssessmentGroupModal,
    getCopyGroupErrorMessage,
    type CopyAssessmentGroupPayload,
    type CopyAssessmentGroupResponse,
} from "@/components/assessment-groups/copy-assessment-group-modal";
import Link from "next/link";
import { Check, CheckSquare, Copy, Layers, Loader2, Minus, Pencil, Plus, Trash2, ArrowLeft, ChevronDown, ChevronRight } from "lucide-react";
import { cn } from "@/lib/utils";
import type { ClassItem } from "@/types/class";

// Extend Subject basic type
type SubjectItem = {
    id?: EntityId;
    uuid?: EntityId;
    title?: string | null;
    parent_id?: string | null;
    // The backend preloads Subjects.Book.Children on assigned group rows.
    children?: SubjectItem[] | null;
};

type SelectionState = "all" | "partial" | "none";

// Assessment Group Data
type AssessmentGroupSubject = {
    id: EntityId;
    book_id: EntityId;
    book?: SubjectItem | null;
} | null;

type AssessmentGroup = {
    id: EntityId;
    name: string;
    class_id: string;
    school_id?: string | null;
    subjects?: AssessmentGroupSubject[];
};

const getNodeId = (node: SubjectItem): string => String(getEntityId(node));

/** Direct children from the full catalog, merged with any preloaded `children` (deduped by id). */
const getSubjectChildren = (node: SubjectItem, all: SubjectItem[]): SubjectItem[] => {
    const nodeId = getNodeId(node);
    const fromCatalog = all.filter((s) => String(s.parent_id) === nodeId);
    const preloaded = (node.children ?? []).filter((c): c is SubjectItem => Boolean(c));
    const seen = new Set<string>();
    return [...fromCatalog, ...preloaded].filter((s) => {
        const id = getNodeId(s);
        if (!id || seen.has(id)) return false;
        seen.add(id);
        return true;
    });
};

// Recursively collect every descendant of a subject (Level 2, Level 3, ...),
// so assigning a parent also assigns all of its indicators.
const getDescendants = (parentId: string, all: SubjectItem[], visited = new Set<string>()): SubjectItem[] => {
    const key = String(parentId);
    if (visited.has(key)) return []; // guard against malformed cyclic data
    visited.add(key);
    const direct = all.filter((s) => String(s.parent_id) === key);
    return direct.flatMap((child) => [child, ...getDescendants(getNodeId(child), all, visited)]);
};

/**
 * Tri-state selection of a tree node, derived strictly from checked leaves:
 * - Leaf nodes (no children, including leaf Level-1 subjects): "all" if selected else "none".
 * - Container nodes (has children):
 *   - 0 checked leaves -> "none" (never "partial" even if orphan container ID is in `selected`)
 *   - all leaves checked -> "all"
 *   - otherwise -> "partial"
 */
const getNodeSelectionState = (nodeId: string, all: SubjectItem[], selected: Set<string>): SelectionState => {
    const descendants = getDescendants(nodeId, all);
    if (descendants.length === 0) {
        return selected.has(nodeId) ? "all" : "none";
    }
    const leaves = descendants.filter((d) => !all.some((s) => String(s.parent_id) === getNodeId(d)));
    if (leaves.length === 0) {
        return "none";
    }
    const checkedLeaves = leaves.filter((l) => selected.has(getNodeId(l))).length;
    if (checkedLeaves === 0) return "none";
    if (checkedLeaves === leaves.length) return "all";
    return "partial";
};

/**
 * Normalize & prune selection to strict leaf-explicit entries:
 * - Keeps ONLY explicit leaves present in `all` (including leaf Level-1 subjects with no children).
 * - Prunes any container node that has 0 selected leaf descendants.
 * - Re-adds ancestors up to Level-1 root for every selected leaf.
 */
const pruneSelection = (rawIds: Iterable<string>, all: SubjectItem[]): Set<string> => {
    const rawSet = new Set(Array.from(rawIds, (id) => String(id).trim()).filter(Boolean));
    if (all.length === 0) return rawSet;

    const byId = new Set(all.map(getNodeId).filter(Boolean));
    const hasChildren = new Set<string>();
    all.forEach((s) => {
        if (s.parent_id) hasChildren.add(String(s.parent_id));
    });

    const pruned = new Set<string>();
    rawSet.forEach((id) => {
        if (byId.has(id) && !hasChildren.has(id)) {
            pruned.add(id);
        }
    });

    Array.from(pruned).forEach((leafId) => {
        getAncestors(leafId, all).forEach((ancestor) => {
            const ancestorId = getNodeId(ancestor);
            if (ancestorId) pruned.add(ancestorId);
        });
    });

    return pruned;
};

/**
 * Returns true iff `node` is an explicitly assigned leaf OR has at least one
 * explicitly assigned descendant leaf (never auto-expands unchecked descendants).
 */
const hasExplicitAssignedLeaf = (
    node: SubjectItem,
    all: SubjectItem[],
    assignedIds: Set<string>,
    visited = new Set<string>(),
): boolean => {
    const nodeId = getNodeId(node);
    if (!nodeId || visited.has(nodeId)) return false;
    visited.add(nodeId);
    const children = getSubjectChildren(node, all);
    if (children.length === 0) {
        return assignedIds.has(nodeId);
    }
    return children.some((child) => hasExplicitAssignedLeaf(child, all, assignedIds, visited));
};

/** Immediate parent first, up to the Level 1 root book. */
const getAncestors = (nodeId: string, all: SubjectItem[]): SubjectItem[] => {
    const ancestors: SubjectItem[] = [];
    const seen = new Set<string>([String(nodeId)]);
    let current = all.find((s) => getNodeId(s) === String(nodeId));
    while (current?.parent_id) {
        const parentId = String(current.parent_id);
        if (seen.has(parentId)) break;
        const parent = all.find((s) => getNodeId(s) === parentId);
        if (!parent || !getNodeId(parent)) break;
        seen.add(parentId);
        ancestors.push(parent);
        current = parent;
    }
    return ancestors;
};

/** Toggle a node with its whole subtree and reconcile every ancestor row. */
const setNodeChecked = (next: Set<string>, nodeId: string, all: SubjectItem[], checked: boolean) => {
    const idsToToggle = [nodeId, ...getDescendants(nodeId, all).map(getNodeId)];
    idsToToggle.forEach((id) => {
        if (checked) next.add(id);
        else next.delete(id);
    });

    getAncestors(nodeId, all).forEach((ancestor) => {
        const ancestorId = getNodeId(ancestor);
        if (checked) {
            // Always register the root book so g.subjects keeps its Level 1 entry.
            next.add(ancestorId);
            return;
        }
        next.delete(ancestorId);
        // Keep the ancestor only if a sibling/leaf below it is still selected.
        if (getNodeSelectionState(ancestorId, all, next) !== "none") next.add(ancestorId);
    });
};

export default function AssessmentGroupsPage() {
    const { id: classId } = useParams() as { id: string };
    const { selectedSchoolId } = useSchool();
    const queryClient = useQueryClient();
    const { showToast } = useToast();
    const [formError, setFormError] = useState<string | null>(null);

    const [formName, setFormName] = useState("");
    const [editingGroup, setEditingGroup] = useState<AssessmentGroup | null>(null);
    const [openModal, setOpenModal] = useState(false);
    const [deleteTarget, setDeleteTarget] = useState<AssessmentGroup | null>(null);

    // States for Copy Group Dialog
    const [copyTarget, setCopyTarget] = useState<AssessmentGroup | null>(null);
    const [copyError, setCopyError] = useState<string | null>(null);
    const [copyingGroupId, setCopyingGroupId] = useState<string | null>(null);

    // States for Assign Subjects Dialog
    const [assignGroup, setAssignGroup] = useState<AssessmentGroup | null>(null);
    const [selectedBooks, setSelectedBooks] = useState<Set<string>>(new Set());

    // States for Table Collapse
    const [expandedGroups, setExpandedGroups] = useState<Set<string>>(new Set());
    const [expandedParents, setExpandedParents] = useState<Set<string>>(new Set());
    const [expandedChildren, setExpandedChildren] = useState<Set<string>>(new Set());

    const toggleGroupExpand = (id: string) => setExpandedGroups((p) => { const n = new Set(p); if (n.has(id)) n.delete(id); else n.add(id); return n; });
    const toggleParentExpand = (id: string) => setExpandedParents((p) => { const n = new Set(p); if (n.has(id)) n.delete(id); else n.add(id); return n; });
    const toggleChildExpand = (id: string) => setExpandedChildren((p) => { const n = new Set(p); if (n.has(id)) n.delete(id); else n.add(id); return n; });

    // Fetch groups
    const role = auth.getRole();
    const username = auth.getUsername();
    const jwtSchoolId = auth.getSchoolId();
    const isSuperAdmin = role === "super_admin";

    const { data: groups, isLoading } = useQuery({
        queryKey: ["assessment-groups", classId, selectedSchoolId, role ?? "", username ?? ""],
        queryFn: async () => {
            const res = await api.get<{ data: AssessmentGroup[] }>(`/classes/${classId}/assessment-groups`);
            return res.data;
        },
    });

    // Fetch classes in the same school for target class selector when copying a group
    const sourceSchoolId =
        copyTarget?.school_id ??
        groups?.data?.[0]?.school_id ??
        (isSuperAdmin ? selectedSchoolId : null) ??
        undefined;

    const classesQuery = useQuery({
        queryKey: ["classes-lookup", isSuperAdmin ? (sourceSchoolId ?? "pending") : (selectedSchoolId ?? jwtSchoolId ?? "tenant"), role ?? "", username ?? ""],
        enabled: !isSuperAdmin || Boolean(sourceSchoolId),
        queryFn: async () => {
            const url = isSuperAdmin && sourceSchoolId
                ? `/classes?offset=0&limit=200&school_id=${encodeURIComponent(sourceSchoolId)}`
                : "/classes?offset=0&limit=200";
            const res = await api.get<ListResponse<ClassItem>>(url);
            return res.data;
        },
        staleTime: 60_000,
    });

    const availableClasses = useMemo(() => {
        const list = classesQuery.data?.data ?? [];
        if (!sourceSchoolId) return list;
        return list.filter((item) => !item.school_id || String(item.school_id) === String(sourceSchoolId));
    }, [classesQuery.data?.data, sourceSchoolId]);

    // Fetch all subjects for assignment (scoped to group/source school for super_admin)
    const assignSchoolId = assignGroup?.school_id ?? sourceSchoolId ?? undefined;
    const subjectsQuery = useQuery({
        queryKey: ["assessment-groups-subjects", isSuperAdmin ? (assignSchoolId ?? "pending") : (selectedSchoolId ?? jwtSchoolId ?? "tenant"), role ?? "", username ?? ""],
        enabled: !isSuperAdmin || Boolean(assignSchoolId),
        queryFn: async () => {
            const url = isSuperAdmin && assignSchoolId
                ? `/subjects?offset=0&limit=1000&school_id=${encodeURIComponent(assignSchoolId)}`
                : "/subjects?offset=0&limit=1000";
            const res = await api.get<ListResponse<SubjectItem>>(url);
            return res.data;
        },
    });

    const createMutation = useMutation({
        mutationFn: (name: string) => api.post("/assessment-groups", { name, class_id: classId }),
        onSuccess: () => {
            queryClient.invalidateQueries({ queryKey: ["assessment-groups", classId] });
            setOpenModal(false);
            setFormError(null);
            showToast("Kelompok penilaian berhasil dibuat", "success");
        },
        onError: (err: unknown) => { const message = getErrorMessage(err, "Gagal membuat kelompok"); setFormError(message); showToast(message, "error"); },
    });

    const updateMutation = useMutation({
        mutationFn: ({ id, name }: { id: string; name: string }) => api.put(`/assessment-groups/${id}`, { name }),
        onSuccess: () => {
            queryClient.invalidateQueries({ queryKey: ["assessment-groups", classId] });
            setOpenModal(false);
            setFormError(null);
            showToast("Kelompok berhasil diupdate", "success");
        },
        onError: (err: unknown) => { const message = getErrorMessage(err, "Gagal update kelompok"); setFormError(message); showToast(message, "error"); },
    });

    const deleteMutation = useMutation({
        mutationFn: (id: string) => api.delete(`/assessment-groups/${id}`),
        onSuccess: () => {
            queryClient.invalidateQueries({ queryKey: ["assessment-groups", classId] });
            setDeleteTarget(null);
            showToast("Kelompok berhasil dihapus", "success");
        },
        onError: (err: unknown) => { const message = getErrorMessage(err, "Gagal menghapus"); showToast(message, "error"); },
    });

    const assignMutation = useMutation({
        mutationFn: (groupId: string) => {
            const allSubjects = subjectsQuery.data?.data ?? [];
            const bookIds = Array.from(pruneSelection(selectedBooks, allSubjects));
            return api.put(`/assessment-groups/${groupId}/subjects`, { book_ids: bookIds });
        },
        onSuccess: () => {
            queryClient.invalidateQueries({ queryKey: ["assessment-groups", classId] });
            setAssignGroup(null);
            showToast("Mata pelajaran berhasil diatur", "success");
        },
        onError: () => showToast("Gagal mengatur mata pelajaran", "error"),
    });

    const copyMutation = useMutation({
        mutationFn: async ({ groupId, payload }: { groupId: string; payload: CopyAssessmentGroupPayload }) => {
            // Backend menentukan sekolah dari tenant/grup sumber — jangan pernah kirim school_id.
            const cleanPayload: CopyAssessmentGroupPayload = auth.stripSchoolId({
                name: payload.name,
                class_id: payload.class_id,
            });
            const res = await api.post<CopyAssessmentGroupResponse>(
                `/assessment-groups/${groupId}/copy`,
                cleanPayload,
            );
            return res.data;
        },
        onMutate: ({ groupId }) => {
            setCopyingGroupId(groupId);
            setCopyError(null);
        },
        onSuccess: (res, variables) => {
            const targetClassId = variables.payload.class_id;
            const copiedSubjects = res?.data?.subjects ?? [];
            const createdName = res?.data?.name || variables.payload.name;
            const targetClassName = availableClasses.find((cls) => String(getEntityId(cls)) === targetClassId)?.name;

            queryClient.invalidateQueries({ queryKey: ["assessment-groups", targetClassId] });
            queryClient.invalidateQueries({ queryKey: ["class-detail-groups", targetClassId] });

            setCopyTarget(null);
            setCopyError(null);

            const targetSuffix = targetClassName ? ` ke kelas "${targetClassName}"` : "";
            const tpSuffix = copiedSubjects.length > 0 ? ` (${copiedSubjects.length} TP)` : "";
            showToast(`Kelompok "${createdName}" berhasil disalin${targetSuffix}${tpSuffix}`, "success");
        },
        onError: (err: unknown) => {
            const message = getCopyGroupErrorMessage(err);
            setCopyError(message);
            showToast(message, "error");
        },
        onSettled: () => {
            setCopyingGroupId(null);
        },
    });

    const openCopyModal = (g: AssessmentGroup) => {
        if (copyMutation.isPending) return;
        setCopyError(null);
        setCopyTarget(g);
    };

    const openCreateModal = () => {
        setEditingGroup(null);
        setFormName("");
        setOpenModal(true);
    };

    const openEditModal = (g: AssessmentGroup) => {
        setEditingGroup(g);
        setFormName(g.name);
        setOpenModal(true);
    };

    const onSubmit = (e: React.FormEvent) => {
        e.preventDefault();
        if (editingGroup) {
            updateMutation.mutate({ id: getEntityId(editingGroup) as string, name: formName });
        } else {
            createMutation.mutate(formName);
        }
    };

    const openAssignModal = (g: AssessmentGroup) => {
        setAssignGroup(g);
        const existingIds = (g.subjects || []).filter((s): s is NonNullable<typeof s> => Boolean(s)).map((s) => String(s.book_id));
        const allSubjects = subjectsQuery.data?.data ?? [];
        setSelectedBooks(pruneSelection(existingIds, allSubjects));
    };

    // If the subject catalog finishes loading after the modal is opened, prune any
    // legacy 0-leaf container IDs immediately so no false partial state renders.
    useEffect(() => {
        const allSubjects = subjectsQuery.data?.data;
        if (!assignGroup || !allSubjects || allSubjects.length === 0) return;
        setSelectedBooks((prev) => {
            const pruned = pruneSelection(prev, allSubjects);
            if (pruned.size === prev.size && Array.from(pruned).every((id) => prev.has(id))) {
                return prev;
            }
            return pruned;
        });
    }, [assignGroup, subjectsQuery.data?.data]);

    const toggleSubject = (parent: SubjectItem, allSubjects: SubjectItem[]) => {
        const pId = getNodeId(parent);
        setSelectedBooks((prev) => {
            const next = new Set(prev);
            const state = getNodeSelectionState(pId, allSubjects, prev);
            // "partial" behaves like unchecked: a single click selects everything.
            setNodeChecked(next, pId, allSubjects, state !== "all");
            return next;
        });
    };

    const toggleChildSubject = (childId: string, allSubjects: SubjectItem[]) => {
        setSelectedBooks((prev) => {
            const next = new Set(prev);
            const state = getNodeSelectionState(childId, allSubjects, prev);
            // Also used for Level 3 leaves: setNodeChecked registers the root
            // ancestor as well, so the group always keeps its Level 1 book.
            setNodeChecked(next, childId, allSubjects, state !== "all");
            return next;
        });
    };

    return (
        <>
            <div className="mb-4 flex items-center justify-between">
                <div>
                    <Link href="/classes" className="inline-flex items-center gap-1.5 text-sm font-medium text-slate-500 hover:text-indigo-600 mb-2 transition">
                        <ArrowLeft className="size-4" /> Kembali ke Daftar Kelas
                    </Link>
                    <h1 className="text-2xl font-semibold">Kelompok Penilaian</h1>
                    <p className="text-sm text-slate-500 mt-1">Kelola kelompok nilai &amp; mata pelajaran untuk rapor kelas ini.</p>
                </div>
                <button
                    onClick={openCreateModal}
                    className="inline-flex items-center gap-2 rounded-xl bg-indigo-600 px-3 py-2 text-sm font-medium text-white transition hover:bg-indigo-700"
                >
                    <Plus className="size-4" /> Kelompok Baru
                </button>
            </div>

            <div className="overflow-hidden rounded-2xl border border-slate-200 bg-white">
                <table className="w-full text-left text-sm text-slate-600">
                    <thead className="bg-slate-50 text-slate-500 border-b border-slate-200">
                        <tr>
                            <th className="w-8 px-4 py-3"></th>
                            <th className="px-4 py-3 font-medium">Nama Kelompok / Mata Pelajaran</th>
                            <th className="px-4 py-3 font-medium">Info</th>
                            <th className="px-4 py-3 text-right font-medium">Aksi</th>
                        </tr>
                    </thead>
                    <tbody className="divide-y divide-slate-100">
                        {isLoading && (
                            <tr><td colSpan={4} className="p-8 text-center text-slate-400">Memuat data...</td></tr>
                        )}
                        {!isLoading && groups?.data?.length === 0 && (
                            <tr>
                                <td colSpan={4} className="p-12 text-center text-slate-500">
                                    <Layers className="mx-auto size-10 text-slate-300 mb-3" />
                                    <h3 className="text-lg font-medium text-slate-900">Belum ada kelompok</h3>
                                    <p className="text-sm text-slate-500 mt-1">Buat kelompok penilaian baru untuk mengatur strukturnya.</p>
                                </td>
                            </tr>
                        )}
                        {groups?.data?.map((g) => {
                            const gId = getEntityId(g) as string;
                            const isGroupExpanded = expandedGroups.has(gId);
                            const subjects = (g.subjects || []).filter((s): s is NonNullable<typeof s> => Boolean(s));
                            // The group may store Level 1 roots + explicit leaves without intermediate
                            // rows, so resolve the hierarchy from the full subject catalog.
                            const allSubjects = subjectsQuery.data?.data ?? [];
                            const assignedBookIds = new Set(subjects.map((s) => String(s.book_id)));
                            const parentSubjects = subjects.filter((s) =>
                                Boolean(s.book && !s.book.parent_id) &&
                                hasExplicitAssignedLeaf(s.book ?? { id: String(s.book_id) }, allSubjects, assignedBookIds)
                            );

                            return (
                                <React.Fragment key={gId}>
                                    <tr className="bg-white hover:bg-slate-50 transition group">
                                        <td className="px-4 py-3">
                                            {subjects.length > 0 && (
                                                <button onClick={() => toggleGroupExpand(gId)} className="inline-flex min-h-11 min-w-11 items-center justify-center text-slate-400 hover:text-slate-700">
                                                    {isGroupExpanded ? <ChevronDown className="size-4" /> : <ChevronRight className="size-4" />}
                                                </button>
                                            )}
                                        </td>
                                        <td className="px-4 py-3 font-semibold text-slate-900 flex items-center gap-2">
                                            <Layers className="size-4 text-indigo-500" />
                                            {g.name}
                                        </td>
                                        <td className="px-4 py-3">
                                            <span className="inline-flex rounded-full bg-indigo-50 text-indigo-700 px-2 py-0.5 text-xs font-medium">
                                                {parentSubjects.length} mapel
                                            </span>
                                        </td>
                                        <td className="px-4 py-3 text-right">
                                            <div className="flex justify-end gap-1 opacity-80 transition-opacity duration-150 group-hover:opacity-100 group-focus-within:opacity-100">
                                                <button type="button" onClick={() => openAssignModal(g)} className="inline-flex min-h-11 min-w-11 items-center justify-center rounded text-slate-500 hover:text-indigo-600 hover:bg-indigo-50 focus-visible:opacity-100" title="Atur Mapel" aria-label={`Atur mapel ${g.name}`}>
                                                    <CheckSquare className="size-4.5" />
                                                </button>
                                                <button
                                                    type="button"
                                                    onClick={() => openCopyModal(g)}
                                                    disabled={copyMutation.isPending}
                                                    className="inline-flex min-h-11 min-w-11 items-center justify-center gap-1.5 rounded-lg px-2.5 text-xs font-medium text-slate-600 transition duration-150 hover:bg-emerald-50 hover:text-emerald-700 focus-visible:opacity-100 disabled:cursor-not-allowed disabled:opacity-50"
                                                    title="Salin Kelompok ke Kelas Lain"
                                                    aria-label={`Salin kelompok ${g.name}`}
                                                >
                                                    {copyMutation.isPending && copyingGroupId === gId ? (
                                                        <Loader2 className="size-4 animate-spin text-emerald-600" aria-hidden="true" />
                                                    ) : (
                                                        <Copy className="size-4" aria-hidden="true" />
                                                    )}
                                                    <span className="hidden sm:inline">
                                                        {copyMutation.isPending && copyingGroupId === gId ? "Menyalin..." : "Salin"}
                                                    </span>
                                                </button>
                                                <button type="button" onClick={() => openEditModal(g)} className="inline-flex min-h-11 min-w-11 items-center justify-center rounded text-slate-500 hover:text-indigo-600 hover:bg-indigo-50 focus-visible:opacity-100" title="Ubah Kelompok" aria-label={`Ubah kelompok ${g.name}`}>
                                                    <Pencil className="size-4.5" />
                                                </button>
                                                <button type="button" onClick={() => setDeleteTarget(g)} className="inline-flex min-h-11 min-w-11 items-center justify-center rounded text-slate-500 hover:text-rose-600 hover:bg-rose-50 focus-visible:opacity-100" title="Hapus Kelompok" aria-label={`Hapus kelompok ${g.name}`}>
                                                    <Trash2 className="size-4.5" />
                                                </button>
                                            </div>
                                        </td>
                                    </tr>

                                    {/* Parent Subjects rendered conditionally */}
                                    {isGroupExpanded && parentSubjects.map((ps) => {
                                        const psId = String(ps.book_id ?? "");
                                        const level2Subjects = getSubjectChildren(ps.book ?? { id: psId }, allSubjects);
                                        // Strict leaf-explicit filtering: a Level 2 row is active ONLY if it is
                                        // an explicitly assigned leaf or contains at least one explicitly assigned leaf.
                                        const activeChildren = level2Subjects.filter((c) =>
                                            hasExplicitAssignedLeaf(c, allSubjects, assignedBookIds)
                                        );

                                        const pKey = `${gId}-${psId}`;
                                        const isParentExpanded = expandedParents.has(pKey);

                                        return (
                                            <React.Fragment key={pKey}>
                                                <tr className="bg-slate-50/50 hover:bg-slate-50 transition border-t border-slate-100">
                                                    <td className="px-4 py-2"></td>
                                                    <td className="px-4 py-2 flex items-center gap-2 pl-8">
                                                        {activeChildren.length > 0 ? (
                                                            <button onClick={() => toggleParentExpand(pKey)} className="inline-flex min-h-11 min-w-11 items-center justify-center text-slate-400 hover:text-slate-700">
                                                                {isParentExpanded ? <ChevronDown className="size-3.5" /> : <ChevronRight className="size-3.5" />}
                                                            </button>
                                                        ) : (
                                                            <span className="w-3.5" />
                                                        )}
                                                        <span className="text-slate-700 font-medium">{ps.book?.title || "Tanpa Nama"}</span>
                                                    </td>
                                                    <td className="px-4 py-2">
                                                        {activeChildren.length > 0 && <span className="text-xs text-slate-400 font-medium">{activeChildren.length} sub-mata pelajaran</span>}
                                                    </td>
                                                    <td className="px-4 py-2"></td>
                                                </tr>

                                                {/* Child Subjects (Level 2) and their indicators (Level 3) */}
                                                {isParentExpanded && activeChildren.map(cs => {
                                                    const csId = getNodeId(cs);
                                                    const activeGrandchildren = getSubjectChildren(cs, allSubjects).filter((gc) =>
                                                        hasExplicitAssignedLeaf(gc, allSubjects, assignedBookIds)
                                                    );
                                                    const cKey = `${pKey}-${csId}`;
                                                    const isChildExpanded = expandedChildren.has(cKey);

                                                    return (
                                                        <React.Fragment key={cKey}>
                                                            <tr className="bg-slate-50 hover:bg-slate-100 transition">
                                                                <td className="px-4 py-1.5"></td>
                                                                <td className="px-4 py-1.5 flex items-center gap-2 pl-16 text-slate-500">
                                                                    {activeGrandchildren.length > 0 ? (
                                                                        <button onClick={() => toggleChildExpand(cKey)} className="inline-flex min-h-8 min-w-8 items-center justify-center text-slate-400 hover:text-slate-700">
                                                                            {isChildExpanded ? <ChevronDown className="size-3.5" /> : <ChevronRight className="size-3.5" />}
                                                                        </button>
                                                                    ) : (
                                                                        <span className="h-px w-3 bg-slate-300" />
                                                                    )}
                                                                    <span className="text-[13px]">{cs.title || "Tanpa Nama"}</span>
                                                                </td>
                                                                <td className="px-4 py-1.5">
                                                                    {activeGrandchildren.length > 0 && <span className="text-[11px] text-slate-400 font-medium">{activeGrandchildren.length} indikator</span>}
                                                                </td>
                                                                <td className="px-4 py-1.5"></td>
                                                            </tr>
                                                            {isChildExpanded && activeGrandchildren.map(gc => (
                                                                <tr key={`${cKey}-${getNodeId(gc)}`} className="bg-slate-50/70 hover:bg-slate-100 transition">
                                                                    <td className="px-4 py-1.5"></td>
                                                                    <td className="px-4 py-1.5 flex items-center gap-2 pl-24 text-slate-400">
                                                                        <span className="h-px w-3 bg-slate-200"></span>
                                                                        <span className="text-xs">{gc.title || "Tanpa Nama"}</span>
                                                                    </td>
                                                                    <td className="px-4 py-1.5"></td>
                                                                    <td className="px-4 py-1.5"></td>
                                                                </tr>
                                                            ))}
                                                        </React.Fragment>
                                                    );
                                                })}
                                            </React.Fragment>
                                        );
                                    })}
                                </React.Fragment>
                            );
                        })}
                    </tbody>
                </table>
            </div>

            {/* Form Kelompok */}
            <Modal open={openModal} title={editingGroup ? "Ubah Kelompok" : "Kelompok Baru"} onClose={() => setOpenModal(false)}>
                <form onSubmit={onSubmit} className="grid grid-cols-1 gap-4">
                    <FieldError id="assessment-group-error" message={formError} onReload={() => window.location.reload()} />
                    <FormField label="Nama Kelompok" required>
                        <input
                            type="text"
                            autoFocus
                            required
                            placeholder='Contoh: Kelompok A, MULOK'
                            className="min-h-11 w-full rounded-xl border border-slate-200 px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100"
                            value={formName}
                            onChange={(e) => setFormName(e.target.value)}
                        />
                    </FormField>
                    <div className="modal-footer flex justify-end gap-2 pt-2">
                        <button type="button" onClick={() => setOpenModal(false)} className="min-h-11 rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50">Batal</button>
                        <button type="submit" disabled={createMutation.isPending || updateMutation.isPending} className="min-h-11 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-medium text-white transition duration-150 hover:bg-indigo-700 disabled:opacity-50">
                            Simpan
                        </button>
                    </div>
                </form>
            </Modal>

            {/* Assign Mapel Modal */}
            <Modal open={!!assignGroup} title={`Atur Mapel: ${assignGroup?.name}`} onClose={() => setAssignGroup(null)}>
                <div className="space-y-4">
                    <p className="text-sm text-slate-500">
                        Pilih mata pelajaran yang akan dimasukkan ke dalam kelompok ini.
                    </p>
                    <div className="max-h-[50vh] overflow-y-auto rounded-xl border border-slate-200">
                        {subjectsQuery.isLoading && <p className="p-4 text-center text-sm text-slate-500">Memuat mata pelajaran...</p>}
                        {!subjectsQuery.isLoading && (() => {
                            const allSubjects = subjectsQuery.data?.data || [];
                            const parents = allSubjects.filter(s => !s.parent_id);

                            const renderNode = (node: SubjectItem, depth: number, visited: Set<string>): React.ReactNode => {
                                const nodeId = getNodeId(node);
                                if (!nodeId || visited.has(nodeId)) return null;
                                const nextVisited = new Set(visited);
                                nextVisited.add(nodeId);

                                const state = getNodeSelectionState(nodeId, allSubjects, selectedBooks);
                                const children = allSubjects.filter(s => String(s.parent_id) === nodeId);

                                const labelClass =
                                    depth === 0
                                        ? "flex cursor-pointer select-none items-center gap-3 p-3 transition hover:bg-slate-50"
                                        : depth === 1
                                            ? "flex cursor-pointer select-none items-center gap-3 p-2 transition hover:bg-slate-50"
                                            : "flex cursor-pointer select-none items-center gap-2 p-1.5 transition hover:bg-slate-50";
                                const boxClass =
                                    depth === 0 ? "size-5" : depth === 1 ? "size-4" : "size-3.5";
                                const iconClass =
                                    depth >= 2 ? "size-2.5" : "size-3.5";
                                const textClass =
                                    depth === 0
                                        ? "text-sm font-semibold text-slate-800"
                                        : depth === 1
                                            ? "text-sm text-slate-600"
                                            : "text-xs text-slate-500";
                                const indentClass =
                                    depth === 0
                                        ? "ml-8 border-l-2 border-slate-100 pl-2"
                                        : "ml-7 border-l-2 border-slate-100 pl-2";

                                return (
                                    <div key={nodeId} className="flex flex-col">
                                        <label className={labelClass}>
                                            <div className="relative flex items-center">
                                                <input
                                                    type="checkbox"
                                                    className="peer sr-only"
                                                    checked={state === "all"}
                                                    aria-checked={state === "partial" ? "mixed" : state === "all"}
                                                    onChange={() =>
                                                        depth === 0
                                                            ? toggleSubject(node, allSubjects)
                                                            : toggleChildSubject(nodeId, allSubjects)
                                                    }
                                                />
                                                <div className={cn(
                                                    "flex items-center justify-center rounded border transition peer-focus-visible:ring-2 peer-focus-visible:ring-indigo-200",
                                                    boxClass,
                                                    state === "all" && "border-indigo-600 bg-indigo-600 text-white",
                                                    state === "partial" && "border-indigo-500 bg-indigo-50 text-indigo-700",
                                                    state === "none" && "border-slate-300 bg-white",
                                                )}>
                                                    {state === "all" && <Check className={cn(iconClass, "text-white stroke-[3]")} />}
                                                    {state === "partial" && <Minus className={cn(iconClass, "stroke-[3]")} />}
                                                </div>
                                            </div>
                                            <span className={textClass}>{node.title}</span>
                                        </label>

                                        {children.length > 0 && (
                                            <div className={indentClass}>
                                                {children.map((child) => renderNode(child, depth + 1, nextVisited))}
                                            </div>
                                        )}
                                    </div>
                                );
                            };

                            return (
                                <div className="divide-y divide-slate-100">
                                    {parents.map((parent) => renderNode(parent, 0, new Set()))}
                                </div>
                            );
                        })()}
                    </div>
                    <div className="modal-footer flex justify-end gap-2 pt-2">
                        <button type="button" onClick={() => setAssignGroup(null)} className="min-h-11 rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50">Batal</button>
                        <button
                            onClick={() => assignMutation.mutate(getEntityId(assignGroup!) as string)}
                            disabled={assignMutation.isPending || subjectsQuery.isLoading}
                            className="min-h-11 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-medium text-white transition duration-150 hover:bg-indigo-700 disabled:opacity-50"
                        >
                            Simpan Perubahan
                        </button>
                    </div>
                </div>
            </Modal>

            {/* Salin Kelompok Penilaian */}
            <CopyAssessmentGroupModal
                sourceGroup={copyTarget}
                currentClassId={classId}
                classes={availableClasses}
                classesLoading={classesQuery.isLoading}
                classesError={classesQuery.isError}
                onRetryClasses={() => {
                    void classesQuery.refetch();
                }}
                isPending={copyMutation.isPending}
                serverError={copyError}
                onClearServerError={() => setCopyError(null)}
                onClose={() => {
                    setCopyTarget(null);
                    setCopyError(null);
                }}
                onSubmit={(payload) => {
                    if (!copyTarget) return;
                    copyMutation.mutate({
                        groupId: String(getEntityId(copyTarget)),
                        payload,
                    });
                }}
            />

            {/* Konfirmasi Hapus Kelompok Penilaian */}
            <Modal open={!!deleteTarget} title="Konfirmasi Hapus Kelompok Penilaian" onClose={() => setDeleteTarget(null)}>
                {deleteTarget && (
                    <div className="space-y-4">
                        <p className="text-sm text-slate-700">
                            {`Apakah Anda yakin ingin menghapus kelompok penilaian "${deleteTarget.name}"? Tindakan ini tidak dapat dibatalkan.`}
                        </p>
                        <div className="flex justify-end gap-2">
                            <button type="button" onClick={() => setDeleteTarget(null)} className="min-h-11 rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 transition duration-150 hover:bg-slate-50">
                                Batal
                            </button>
                            <button
                                type="button"
                                onClick={() => deleteMutation.mutate(getEntityId(deleteTarget) as string)}
                                disabled={deleteMutation.isPending}
                                className="min-h-11 rounded-xl bg-rose-600 px-4 py-2 text-sm font-semibold text-white transition duration-150 hover:bg-rose-700 disabled:opacity-60"
                            >
                                {deleteMutation.isPending ? "Menghapus..." : "Ya, Hapus"}
                            </button>
                        </div>
                    </div>
                )}
            </Modal>
        </>
    );
}
