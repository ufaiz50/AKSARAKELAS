"use client";

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  useSyncExternalStore,
  type ReactNode,
} from "react";
import { useQuery } from "@tanstack/react-query";
import { ACTIVE_SCHOOL_STORAGE_KEY, auth, isAdminLike } from "@/lib/auth";
import { api } from "@/lib/api/client";
import {
  getSupportedFases,
  getSupportedGradeLevels,
  inferJenjangFromUnitType,
  normalizeJenjang,
  type Fase,
  type Jenjang,
} from "@/lib/jenjang";
import type { EntityId, ListResponse } from "@/types/api";
import { getEntityId } from "@/types/api";
import type { SubscriptionStatus } from "@/types/school";

export type SchoolOption = {
  id?: string;
  uuid?: string;
  name: string;
  jenjang?: Jenjang | null;
  unit_type?: string;
};

export type SchoolProfileSummary = {
  school_id?: string;
  school_name?: string;
  name?: string;
  unit_type?: string;
  jenjang?: Jenjang | null;
  supported_grade_levels?: number[];
  supported_fases?: string[];
  npsn?: string;
  nsm?: string;
  logo?: string;
  subscription_status?: SubscriptionStatus;
  subscription_expires_at?: string;
  subscription_grace_until?: string | null;
  subscription_plan?: string;
  subscription_plan_id?: EntityId | null;
};

type SchoolContextValue = {
  selectedSchoolId: string | null;
  setSelectedSchoolId: (id: string | null) => void;
  schools: SchoolOption[];
  schoolProfile: SchoolProfileSummary | null;
  schoolJenjang: Jenjang | null;
  isSdSmpSma: boolean;
  supportedGradeLevels: number[];
  supportedFases: Fase[];
  isLoading: boolean;
};

const SchoolContext = createContext<SchoolContextValue | null>(null);

const emptySubscribe = () => () => {};
const getClientSnapshot = () => true;
const getServerSnapshot = () => false;

function readStoredSchoolId(): string | null {
  try {
    return window.localStorage.getItem(ACTIVE_SCHOOL_STORAGE_KEY);
  } catch {
    return null;
  }
}

function writeStoredSchoolId(id: string | null) {
  try {
    if (id) {
      window.localStorage.setItem(ACTIVE_SCHOOL_STORAGE_KEY, id);
    } else {
      window.localStorage.removeItem(ACTIVE_SCHOOL_STORAGE_KEY);
    }
  } catch {
    // storage unavailable
  }
}

export function SchoolProvider({ children }: { children: ReactNode }) {
  const isClient = useSyncExternalStore(emptySubscribe, getClientSnapshot, getServerSnapshot);
  const role = isClient ? auth.getRole() : null;
  const jwtSchoolId = isClient ? auth.getSchoolId() : null;
  const username = isClient ? auth.getUsername() : null;
  const isSuperAdmin = role === "super_admin";
  const isTokenSession = isClient && auth.isTokenSession();
  const canListSchools = isAdminLike(role) && !isTokenSession;
  const hasToken = isClient && Boolean(auth.getToken());

  const ownerKey = isClient && isSuperAdmin ? `${role ?? ""}:${username ?? ""}` : "";
  const [superAdminSelection, setSuperAdminSelection] = useState<{
    ownerKey: string;
    schoolId: string | null;
  } | null>(null);

  // Strictly gate GET /schools to super_admin and admin so non-admin roles never trigger 403 errors.
  const schoolsQuery = useQuery({
    queryKey: ["global-schools", role ?? "", jwtSchoolId ?? "", username ?? ""],
    enabled: hasToken && canListSchools,
    queryFn: async () =>
      (await api.get<ListResponse<SchoolOption>>("/schools?offset=0&limit=1000")).data,
    staleTime: 5 * 60 * 1000,
    retry: false,
  });

  const schools = useMemo(() => schoolsQuery.data?.data ?? [], [schoolsQuery.data?.data]);

  const superAdminCandidateId = useMemo(() => {
    if (!isClient || !isSuperAdmin) return null;
    if (superAdminSelection && superAdminSelection.ownerKey === ownerKey) {
      return superAdminSelection.schoolId;
    }
    return readStoredSchoolId();
  }, [isClient, isSuperAdmin, ownerKey, superAdminSelection]);

  const validatedSuperAdminSchoolId = useMemo(() => {
    if (!isClient || !isSuperAdmin) return null;
    if (schoolsQuery.isLoading || schools.length === 0) {
      return superAdminCandidateId;
    }
    const valid =
      superAdminCandidateId &&
      schools.some((school) => String(getEntityId(school)) === superAdminCandidateId);
    return valid ? superAdminCandidateId : String(getEntityId(schools[0]));
  }, [isClient, isSuperAdmin, schoolsQuery.isLoading, schools, superAdminCandidateId]);

  const selectedSchoolId = useMemo(() => {
    if (!isClient) return null;
    if (!isSuperAdmin) {
      return jwtSchoolId ?? null;
    }
    return validatedSuperAdminSchoolId;
  }, [isClient, isSuperAdmin, jwtSchoolId, validatedSuperAdminSchoolId]);

  // Load school profile for regular authenticated roles (skip for student token sessions to honor F2-SEC-01 allowlist).
  const profileQuery = useQuery({
    queryKey: ["school-profile-header", selectedSchoolId ?? jwtSchoolId ?? "", username ?? ""],
    enabled:
      hasToken &&
      !isTokenSession &&
      (!isSuperAdmin || Boolean(selectedSchoolId) || !schoolsQuery.isLoading),
    queryFn: async () => {
      const qs =
        isSuperAdmin && selectedSchoolId
          ? `?school_id=${encodeURIComponent(selectedSchoolId)}`
          : "";
      const res = await api.get<{ data: SchoolProfileSummary }>(`/schools/profile${qs}`);
      return res.data.data;
    },
    staleTime: 5 * 60 * 1000,
    retry: false,
  });

  useEffect(() => {
    if (!isClient) return;
    if (!isSuperAdmin) {
      writeStoredSchoolId(null);
      return;
    }
    if (schoolsQuery.isLoading) return;
    writeStoredSchoolId(validatedSuperAdminSchoolId);
  }, [isClient, isSuperAdmin, schoolsQuery.isLoading, validatedSuperAdminSchoolId]);

  const setSelectedSchoolId = useCallback(
    (id: string | null) => {
      if (!isSuperAdmin) return;
      setSuperAdminSelection({ ownerKey, schoolId: id });
      writeStoredSchoolId(id);
    },
    [isSuperAdmin, ownerKey],
  );

  const schoolProfile = profileQuery.data ?? null;

  const schoolJenjang = useMemo<Jenjang | null>(() => {
    const fromProfile =
      normalizeJenjang(schoolProfile?.jenjang) ??
      inferJenjangFromUnitType(schoolProfile?.unit_type);
    if (fromProfile) return fromProfile;
    const activeSchool = schools.find((s) => String(getEntityId(s)) === selectedSchoolId);
    if (activeSchool) {
      return (
        normalizeJenjang(activeSchool.jenjang) ?? inferJenjangFromUnitType(activeSchool.unit_type)
      );
    }
    return null;
  }, [schoolProfile, schools, selectedSchoolId]);

  const isSdSmpSma = schoolJenjang !== null;
  const supportedGradeLevels = useMemo(() => {
    if (schoolProfile?.supported_grade_levels?.length) {
      return schoolProfile.supported_grade_levels;
    }
    return getSupportedGradeLevels(schoolJenjang);
  }, [schoolProfile?.supported_grade_levels, schoolJenjang]);

  const supportedFases = useMemo<Fase[]>(() => {
    return getSupportedFases(schoolJenjang);
  }, [schoolJenjang]);

  const value = useMemo<SchoolContextValue>(
    () => ({
      selectedSchoolId,
      setSelectedSchoolId,
      schools,
      schoolProfile,
      schoolJenjang,
      isSdSmpSma,
      supportedGradeLevels,
      supportedFases,
      isLoading: (canListSchools && schoolsQuery.isLoading) || profileQuery.isLoading,
    }),
    [
      selectedSchoolId,
      setSelectedSchoolId,
      schools,
      schoolProfile,
      schoolJenjang,
      isSdSmpSma,
      supportedGradeLevels,
      supportedFases,
      canListSchools,
      schoolsQuery.isLoading,
      profileQuery.isLoading,
    ],
  );

  return <SchoolContext.Provider value={value}>{children}</SchoolContext.Provider>;
}

export function useSchool(): SchoolContextValue {
  const context = useContext(SchoolContext);
  if (!context) throw new Error("useSchool must be used within SchoolProvider");
  return context;
}
