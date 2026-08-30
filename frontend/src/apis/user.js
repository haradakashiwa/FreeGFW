import { useTrigger } from "../utils/fetcher";
import { useGet } from "../utils/fetcher";

export function useAddUsers() {
    return useTrigger({
        url: '/users',
        method: 'POST'
    });
}

export function useGetUsers() {
    return useGet({
        url: '/users'
    })
}

export function useDeleteUser({ id }) {
    return useTrigger({
        url: `/users/${id}`,
        method: 'DELETE'
    })
}

export function useUpdateUser({ id = '' }) {
    return useTrigger({
        url: `/users/${id}`,
        method: 'PUT'
    })
}

export function useGetUserProfile({ id = '', run = true }) {
    return useGet({
        url: `/users/${id}/profile`,
        run: run && !!id
    })
}

export function usePreviewUserProfile({ id = '' }) {
    return useTrigger({
        url: `/users/${id}/profile/preview`,
        method: 'POST'
    })
}

export function useUpdateUserProfile({ id = '' }) {
    return useTrigger({
        url: `/users/${id}/profile`,
        method: 'PUT'
    })
}

export function useDeleteUserProfile({ id = '' }) {
    return useTrigger({
        url: `/users/${id}/profile`,
        method: 'DELETE'
    })
}
